package data

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// genServiceDataGo is the app-new service data.go skeleton: additive seam
// markers inside the construct each component extends.
const genServiceDataGo = `// Package data 是骨架期的数据装配层。
package data

import "github.com/google/wire"

// ProviderSet 登记 data 的构造器。
var ProviderSet = wire.NewSet(
	NewData,
	// kratos-kit:providers
)

type Data struct {
	// kratos-kit:data-fields
}

func NewData(
	// kratos-kit:data-params
) (*Data, func(), error) {
	d := &Data{}
	// kratos-kit:data-init
	return d, d.Close, nil
}

func (d *Data) Close() {
	if d == nil {
		return
	}
	// kratos-kit:data-close
}
`

// genInterfaceDataGo is the app-new interface data.go skeleton carrying the
// grpc-client install (clients field + data-downstreams marker).
const genInterfaceDataGo = `package data

import (
	"errors"

	"github.com/google/wire"
	"google.golang.org/grpc"

	"` + genModule + `/app/interface/staff/internal/conf"
)

var ProviderSet = wire.NewSet(
	NewData,
	// kratos-kit:providers
)

type Data struct {
	// kratos-kit:data-fields
	clients map[string]*grpc.ClientConn
	// kratos-kit:data-downstreams
}

func NewData(
	// kratos-kit:data-params
	clientsCfg *conf.Clients,
) (*Data, func(), error) {
	if clientsCfg == nil {
		return nil, nil, errors.New("data: clients 未配置")
	}
	d := &Data{}
	// kratos-kit:data-init
	return d, d.Close, nil
}

func (d *Data) Close() {
	if d == nil {
		return
	}
	// kratos-kit:data-close
	for _, conn := range d.clients {
		if conn != nil {
			_ = conn.Close()
		}
	}
}
`

// genWriteFile writes a fixture file, creating parent directories.
func genWriteFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// genReadFile reads one file relative to a project root.
func genReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// genFileSnapshot renders several files as "rel=content" lines for drift
// assertions.
func genFileSnapshot(t *testing.T, root string, rels ...string) string {
	t.Helper()
	var b strings.Builder
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		fmt.Fprintf(&b, "%s=%s\n", rel, data)
	}
	return b.String()
}

// genTreeSnapshot walks the project root and renders every file as
// "rel=content", so two snapshots can be diffed for idempotency.
func genTreeSnapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (!strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, ".sql")) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s=%s\n", filepath.ToSlash(rel), data)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return b.String()
}

// diffTrees renders the changed lines between two snapshots.
func diffTrees(t *testing.T, before, after string) string {
	t.Helper()
	var b strings.Builder
	beforeLines := strings.Split(before, "\n")
	afterLines := strings.Split(after, "\n")
	for _, line := range afterLines {
		if !containsStr(beforeLines, line) && line != "" {
			b.WriteString("+ ")
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	for _, line := range beforeLines {
		if !containsStr(afterLines, line) && line != "" {
			b.WriteString("- ")
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return b.String()
}

func containsStr(lines []string, line string) bool {
	for _, l := range lines {
		if l == line {
			return true
		}
	}
	return false
}
