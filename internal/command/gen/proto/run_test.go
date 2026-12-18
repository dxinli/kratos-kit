package proto

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const genModule = "github.com/example/demo"

const repoFixture = `package biz

import (
	"context"
	"time"
)

// Store 是表 stores 的领域结构。
type Store struct {
	ID        int64
	Name      string
	Email     *string
	CreatedAt *time.Time
}

// StoreRepo 是表 stores 的仓储端口。
type StoreRepo interface {
	FindByID(ctx context.Context, ID int64) (*Store, error)
	List(ctx context.Context, pageSize int32, pageToken string) (*ListStorePage, error)
	Create(ctx context.Context, m *Store) error
	Update(ctx context.Context, m *Store) error
	Delete(ctx context.Context, ID int64) error
}

type ListStorePage struct {
	Items     []Store
	NextToken string
}
`

// newServiceProject writes a service app with one Repo and one existing proto
// service, and returns the project root.
func newServiceProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	writeFile(t, root, "go.mod", "module "+genModule+"\n\ngo 1.27.4\n")
	writeFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n\n[[app]]\nname = \"fulfillment\"\nlayer = \"service\"\nport = 9004\nimage = \"demo/fulfillment\"\n")
	writeFile(t, root, "app/service/fulfillment/internal/biz/repo.go", repoFixture)
	writeFile(t, root, "api/fulfillment/v1/fulfillment.proto", `syntax = "proto3";

package fulfillment.v1;

option go_package = "`+genModule+`/api/fulfillment/v1;v1";

service Fulfillment {
  rpc Ping(PingRequest) returns (PingResponse);
}

message PingRequest {
  string msg = 1;
}

message PingResponse {
  string msg = 1;
}
`)
	return root
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func readFile2(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func runProto(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut strings.Builder
	cmd := NewCommand()
	if len(args) > 0 && args[0] == "proto" {
		args = args[1:]
	}
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(&errOut, "Error: %v\n", err)
		code = 1
	}
	return out.String(), errOut.String(), code
}

func assertContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("output does not contain %q:\n%s", needle, haystack)
	}
}

// TestGenProtoAllGeneratesStandardCRUDProto proves the command writes the
// source proto only: the five annotated RPCs, the entity message, and no
// compile artifact (no buf step).
func TestGenProtoAllGeneratesStandardCRUDProto(t *testing.T) {
	root := newServiceProject(t)

	stdout, stderr, code := runProto(t, "proto", "fulfillment", "--all")
	if code != 0 {
		t.Fatalf("gen proto exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	assertContains(t, stdout, "generated 1 proto(s)")
	assertContains(t, stdout, "crud proto: api/fulfillment/v1/store.proto")

	content := readFile2(t, root, "api/fulfillment/v1/store.proto")
	for _, want := range []string{
		"package fulfillment.v1;",
		"option go_package = \"" + genModule + "/api/fulfillment/v1;v1\";",
		"service StoreService {",
		"rpc CreateStore(CreateStoreRequest) returns (CreateStoreResponse);",
		"// repo: StoreRepo.Create",
		"rpc GetStore(GetStoreRequest) returns (GetStoreResponse);",
		"// repo: StoreRepo.FindByID",
		"rpc ListStores(ListStoresRequest) returns (ListStoresResponse);",
		"// repo: StoreRepo.List",
		"rpc UpdateStore(UpdateStoreRequest) returns (UpdateStoreResponse);",
		"// repo: StoreRepo.Update",
		"rpc DeleteStore(DeleteStoreRequest) returns (DeleteStoreResponse);",
		"// repo: StoreRepo.Delete",
		"message Store {",
		"  int64 id = 1",
		"  google.protobuf.Timestamp created_at = 2;",
		"  string name = 4;",
		"google.protobuf.FieldMask update_mask = 2;",
		"int32 page_size = 1",
	} {
		assertContains(t, content, want)
	}

	// gen proto runs no tools: the compile artifact is gen api's job.
	if _, err := os.Stat(filepath.Join(root, "api", "fulfillment", "v1", "store.pb.go")); err == nil {
		t.Errorf("gen proto ran buf and wrote store.pb.go; it must only write source protos")
	}
}

// TestGenProtoIdempotent proves a repeated run writes nothing.
func TestGenProtoIdempotent(t *testing.T) {
	root := newServiceProject(t)
	if _, _, code := runProto(t, "proto", "fulfillment", "--all"); code != 0 {
		t.Fatalf("first run failed")
	}
	before := readFile2(t, root, "api/fulfillment/v1/store.proto")
	stdout, _, code := runProto(t, "proto", "fulfillment", "--all")
	if code != 0 {
		t.Fatalf("second run failed")
	}
	assertContains(t, stdout, "nothing to generate")
	if after := readFile2(t, root, "api/fulfillment/v1/store.proto"); after != before {
		t.Errorf("repeated --all changed store.proto")
	}
}

// TestGenProtoRepoSelection proves --repo targets one Repo and unknown names
// are refused.
func TestGenProtoRepoSelection(t *testing.T) {
	newServiceProject(t)
	stdout, stderr, code := runProto(t, "proto", "fulfillment", "--repo", "StoreRepo")
	if code != 0 {
		t.Fatalf("gen proto --repo exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	assertContains(t, stdout, "crud proto: api/fulfillment/v1/store.proto")

	_, stderr, code = runProto(t, "proto", "fulfillment", "--repo", "MissingRepo")
	if code == 0 {
		t.Fatalf("unknown Repo succeeded; want a refusal")
	}
	assertContains(t, stderr, `repo "MissingRepo" not found`)

	stdout, _, code = runProto(t, "proto", "fulfillment", "--repo", "StoreRepo")
	if code != 0 {
		t.Fatalf("second --repo run failed")
	}
	assertContains(t, stdout, "nothing to generate")
}

// TestGenProtoSkipsExistingService proves existence is decided by the proto
// service, not the file name: a hand-written proto at another path is left
// alone.
func TestGenProtoSkipsExistingService(t *testing.T) {
	root := newServiceProject(t)
	writeFile(t, root, "api/fulfillment/v1/stores.proto", `syntax = "proto3";

package fulfillment.v1;

option go_package = "`+genModule+`/api/fulfillment/v1;v1";

service StoreService {
  rpc GetStore(GetStoreRequest) returns (GetStoreResponse);
}

message GetStoreRequest {
  int64 id = 1;
}

message GetStoreResponse {
}
`)
	stdout, stderr, code := runProto(t, "proto", "fulfillment", "--all")
	if code != 0 {
		t.Fatalf("gen proto exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	assertContains(t, stdout, "nothing to generate")
	if _, err := os.Stat(filepath.Join(root, "api", "fulfillment", "v1", "store.proto")); err == nil {
		t.Errorf("gen proto created store.proto although StoreService already exists")
	}
}

// TestGenProtoRefusesPathCollision proves create-only: an existing file at the
// target path is never overwritten when it declares another service.
func TestGenProtoRefusesPathCollision(t *testing.T) {
	root := newServiceProject(t)
	original := "package placeholder\n"
	writeFile(t, root, "api/fulfillment/v1/store.proto", original)

	_, stderr, code := runProto(t, "proto", "fulfillment", "--all")
	if code == 0 {
		t.Fatalf("path collision succeeded; want a refusal")
	}
	assertContains(t, stderr, "does not declare service StoreService")
	if got := readFile2(t, root, "api/fulfillment/v1/store.proto"); got != original {
		t.Errorf("collision overwrote store.proto:\n%s", got)
	}
}

// TestGenProtoInterfaceApp proves interface apps hand-write protos: a plain
// run errors, --check passes.
func TestGenProtoInterfaceApp(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeFile(t, root, "go.mod", "module "+genModule+"\n\ngo 1.27.4\n")
	writeFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n\n[[app]]\nname = \"staff\"\nlayer = \"interface\"\nport = 8080\nimage = \"demo/staff\"\n")

	_, stderr, code := runProto(t, "proto", "staff", "--all")
	if code == 0 {
		t.Fatalf("gen proto on an interface app succeeded; want a refusal")
	}
	assertContains(t, stderr, "interface apps hand-write their protos")

	stdout, stderr, code := runProto(t, "proto", "staff", "--all", "--check")
	if code != 0 {
		t.Fatalf("check on an interface app exit code = %d; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "nothing to check")
}

// TestGenProtoCheck proves --check reports missing protos, writes nothing,
// and passes once they exist.
func TestGenProtoCheck(t *testing.T) {
	root := newServiceProject(t)

	stdout, stderr, code := runProto(t, "proto", "fulfillment", "--all", "--check")
	if code == 0 {
		t.Fatalf("check with a missing proto succeeded; want a drift failure")
	}
	assertContains(t, stdout, "drift: api/fulfillment/v1/store.proto is missing")
	assertContains(t, stderr, "drift detected")
	if _, err := os.Stat(filepath.Join(root, "api", "fulfillment", "v1", "store.proto")); err == nil {
		t.Errorf("--check wrote store.proto")
	}

	if _, _, code := runProto(t, "proto", "fulfillment", "--all"); code != 0 {
		t.Fatalf("generate failed")
	}
	stdout, _, code = runProto(t, "proto", "fulfillment", "--all", "--check")
	if code != 0 {
		t.Fatalf("check after generate exit code = %d; stdout:\n%s", code, stdout)
	}
	assertContains(t, stdout, "proto layer passed")
}

// TestGenProtoDryRun proves --dry-run prints the plan without writing.
func TestGenProtoDryRun(t *testing.T) {
	root := newServiceProject(t)
	stdout, stderr, code := runProto(t, "proto", "fulfillment", "--all", "--dry-run")
	if code != 0 {
		t.Fatalf("dry run exit code = %d; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "plan:")
	assertContains(t, stdout, "crud proto: api/fulfillment/v1/store.proto")
	if _, err := os.Stat(filepath.Join(root, "api", "fulfillment", "v1", "store.proto")); err == nil {
		t.Errorf("dry run wrote store.proto")
	}
}

// TestGenProtoRejectsConflictingFlags proves the flag contract.
func TestGenProtoRejectsConflictingFlags(t *testing.T) {
	newServiceProject(t)
	for _, args := range [][]string{
		{"proto", "fulfillment", "--all", "--repo", "StoreRepo"},
		{"proto", "fulfillment", "--all", "--dry-run", "--check"},
		{"proto", "fulfillment"},
	} {
		if _, _, code := runProto(t, args...); code == 0 {
			t.Errorf("gen proto %v succeeded; want a usage refusal", args)
		}
	}
}

// TestGenProtoNeedsRepoData proves the gen data hint when biz/repo.go is
// missing.
func TestGenProtoNeedsRepoData(t *testing.T) {
	root := newServiceProject(t)
	if err := os.Remove(filepath.Join(root, "app", "service", "fulfillment", "internal", "biz", "repo.go")); err != nil {
		t.Fatalf("remove repo.go: %v", err)
	}
	_, stderr, code := runProto(t, "proto", "fulfillment", "--all")
	if code == 0 {
		t.Fatalf("gen proto without biz/repo.go succeeded; want the gen data hint")
	}
	assertContains(t, stderr, "gen data populates biz/repo.go first")
}

// TestGenProtoWholeRepoWithoutEntity proves --all skips a hand-written Repo
// without an entity struct while --repo refuses it explicitly.
func TestGenProtoWholeRepoWithoutEntity(t *testing.T) {
	root := newServiceProject(t)
	writeFile(t, root, "app/service/fulfillment/internal/biz/repo.go", `package biz

import "context"

type AuditRepo interface {
	Record(ctx context.Context, message string) error
}
`)

	if _, _, code := runProto(t, "proto", "fulfillment", "--all"); code != 0 {
		t.Fatalf("--all with an entity-less Repo failed; want a skip")
	}
	_, stderr, code := runProto(t, "proto", "fulfillment", "--repo", "AuditRepo")
	if code == 0 {
		t.Fatalf("--repo with no entity succeeded; want a refusal")
	}
	assertContains(t, stderr, "has no entity struct")
}

// TestGenProtoNeedsProjectInit proves the metadata hint.
func TestGenProtoNeedsProjectInit(t *testing.T) {
	root := newServiceProject(t)
	if err := os.Remove(filepath.Join(root, "kratos-kit.toml")); err != nil {
		t.Fatalf("remove metadata: %v", err)
	}
	_, stderr, code := runProto(t, "proto", "fulfillment", "--all")
	if code == 0 {
		t.Fatalf("gen proto without metadata succeeded; want the project init hint")
	}
	assertContains(t, stderr, "project init")
}

// TestGenProtoAdminApp proves admin apps use the same CRUD contract
// generation as service apps, located under app/admin/<name>.
func TestGenProtoAdminApp(t *testing.T) {
	root := newServiceProject(t)
	writeFile(t, root, "kratos-kit.toml", strings.Replace(
		readFile2(t, root, "kratos-kit.toml"), `layer = "service"`, `layer = "admin"`, 1))
	if err := os.MkdirAll(filepath.Join(root, "app", "admin"), 0o755); err != nil {
		t.Fatalf("mkdir app/admin: %v", err)
	}
	if err := os.Rename(filepath.Join(root, "app", "service", "fulfillment"),
		filepath.Join(root, "app", "admin", "fulfillment")); err != nil {
		t.Fatalf("move app to app/admin: %v", err)
	}

	stdout, stderr, code := runProto(t, "proto", "fulfillment", "--all")
	if code != 0 {
		t.Fatalf("gen proto admin exit code = %d; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	assertContains(t, stdout, "crud proto: api/fulfillment/v1/store.proto")
	content := readFile2(t, root, "api/fulfillment/v1/store.proto")
	assertContains(t, content, "service StoreService {")
}
