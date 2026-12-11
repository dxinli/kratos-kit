package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// v1ConfProto is the pre-component conf.proto shape: the Database message is
// already inlined and no kratos-kit markers exist anywhere.
const v1ConfProto = `syntax = "proto3";

package conf;

option go_package = "github.com/example/v1/app/service/fulfillment/internal/conf;conf";

import "buf/validate/validate.proto";

message Bootstrap {
  Server server = 1;
  Data data = 2;
}

message Server {
  string name = 1;
}

message Data {
  Database database = 1 [(buf.validate.field).required = true];
}

message Database {
  string driver = 1;
  string source = 2;
  int32 max_open_conns = 3;
  int32 max_idle_conns = 4;
  string conn_max_lifetime = 5;
}
`

const v1ConfigYAML = `server:
  grpc:
    network: tcp
    address: 0.0.0.0:9004
    timeout: 1s
data:
  database:
    driver: pgx
    source: "${DATA_DATABASE_SOURCE:}"
    max_open_conns: 20
    max_idle_conns: 10
    conn_max_lifetime: 30m
`

const v1DataGo = `package data

import (
	"github.com/google/wire"
)

type Data struct {
	// pool is the pgx pool the v1 skeleton created by hand.
	pool any
}

func NewData() (*Data, func(), error) {
	return &Data{}, func() {}, nil
}

var ProviderSet = wire.NewSet(NewData)
`

const v1WireGo = `package main

import (
	"github.com/google/wire"
)

func wireApp() {}
`

const v1MainGo = `package main

func main() {
	wireApp()
}
`

// newV1Fixture builds a pre-component application: the leaf files exist, the
// shared conf.proto inlines the Database message, and nothing carries a
// kratos-kit marker. Only postgres.go matches the manifest's files.
func newV1Fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "go.mod", "module github.com/example/v1\n\ngo 1.27.4\n\nrequire github.com/jackc/pgx/v5 v5.13.0\n")
	writeFixtureFile(t, root, "kratos-kit.toml", `schema = 1

[project]
name = "v1"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "xianke/fulfillment"
`)
	dir := "app/service/fulfillment/"
	writeFixtureFile(t, root, dir+"internal/data/postgres.go", "// user-written pgx pool\npackage data\n")
	writeFixtureFile(t, root, dir+"internal/data/data.go", v1DataGo)
	writeFixtureFile(t, root, dir+"internal/conf/conf.proto", v1ConfProto)
	writeFixtureFile(t, root, dir+"configs/config.yaml", v1ConfigYAML)
	writeFixtureFile(t, root, dir+"cmd/wire.go", v1WireGo)
	writeFixtureFile(t, root, dir+"cmd/main.go", v1MainGo)
	return root
}

// TestAdoptV1ProjectRegistersWithoutRewriting migrates a pre-component app:
// --adopt registers the existing postgres install and leaves every handwritten
// file byte-identical, because v1 files carry no seams to fill.
func TestAdoptV1ProjectRegistersWithoutRewriting(t *testing.T) {
	root := newV1Fixture(t)
	dir := "app/service/fulfillment/"
	before := map[string]string{}
	for _, rel := range []string{
		"internal/data/data.go",
		"internal/data/postgres.go",
		"internal/conf/conf.proto",
		"configs/config.yaml",
		"cmd/wire.go",
		"cmd/main.go",
	} {
		before[rel] = mustRead(t, root, dir+rel)
	}

	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")
	opts.Adopt = true
	if err := Run(opts); err != nil {
		t.Fatalf("adopt install on a v1 project: %v", err)
	}

	for rel, want := range before {
		if got := mustRead(t, root, dir+rel); got != want {
			t.Errorf("adopt rewrote the handwritten %s:\n%s", rel, got)
		}
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir+"internal/conf/conf_postgres.proto"))); err == nil {
		t.Errorf("adopt created conf_postgres.proto on a v1 project whose conf.proto already inlines Database")
	}
	recorded := mustRead(t, root, "kratos-kit.toml")
	if !strings.Contains(recorded, `name = "postgres"`) {
		t.Errorf("adopt did not register postgres:\n%s", recorded)
	}
}
