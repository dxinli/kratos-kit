package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// genConfRegenRunner is the data fake runner with a synthetic conf artifact:
// the shared stale-conf check regenerates into a temp tree, and this runner
// writes canonical bytes there.
type genConfRegenRunner struct {
	*genFakeRunner
	content string
}

func (f *genConfRegenRunner) GenerateConf(req tool.Request) error {
	path := filepath.Join(req.ProjectRoot, filepath.FromSlash(filepath.Join(req.AppDir, "internal", "conf", "conf.pb.go")))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(f.content), 0o644)
}

// TestGenDataCheckDetectsStaleConf proves gen data --check shares the
// stale-conf artifact check: a hand-edited conf.pb.go fails without writing.
func TestGenDataCheckDetectsStaleConf(t *testing.T) {
	root := genFixtureApp(t)
	if _, _, code := runGenWith(t, &genFakeRunner{t: t}, root, "data", "fulfillment", "--all"); code != 0 {
		t.Fatalf("gen data --all failed")
	}
	confPB := filepath.Join(root, "app", "service", "fulfillment", "internal", "conf", "conf.pb.go")
	if err := os.MkdirAll(filepath.Dir(confPB), 0o755); err != nil {
		t.Fatalf("mkdir conf: %v", err)
	}
	if err := os.WriteFile(confPB, []byte("// hand-edited\n"), 0o644); err != nil {
		t.Fatalf("write conf.pb.go: %v", err)
	}

	stdout, _, code := runGenWith(t, &genConfRegenRunner{genFakeRunner: &genFakeRunner{t: t}, content: "// canonical\n"}, root, "data", "fulfillment", "--all", "--check")
	if code == 0 {
		t.Fatalf("gen data --check passed with a stale conf.pb.go, want failure")
	}
	if !strings.Contains(stdout, "conf.pb.go is stale") {
		t.Errorf("check output lacks the stale-conf drift:\n%s", stdout)
	}
	if got := genReadFile(t, confPB); got != "// hand-edited\n" {
		t.Errorf("check rewrote conf.pb.go:\n%s", got)
	}
}

// TestGenDataDownstreamCheckDetectsStaleConf proves downstream mode checks
// the interface app's conf directory, not the project root: a hand-edited
// conf.pb.go fails --check without writing.
func TestGenDataDownstreamCheckDetectsStaleConf(t *testing.T) {
	root := newDownstreamProject(t)
	if _, _, code := runGenWith(t, &fakeRunner{t: t}, root, "data", staffApp, "--downstream", "fulfillment.StoreService"); code != 0 {
		t.Fatalf("gen data --downstream failed")
	}
	confPB := filepath.Join(root, "app", "interface", staffApp, "internal", "conf", "conf.pb.go")
	if err := os.MkdirAll(filepath.Dir(confPB), 0o755); err != nil {
		t.Fatalf("mkdir conf: %v", err)
	}
	if err := os.WriteFile(confPB, []byte("// hand-edited\n"), 0o644); err != nil {
		t.Fatalf("write conf.pb.go: %v", err)
	}

	stdout, _, code := runGenWith(t, &genConfRegenRunner{genFakeRunner: &genFakeRunner{t: t}, content: "// canonical\n"}, root, "data", staffApp, "--downstream", "fulfillment.StoreService", "--check")
	if code == 0 {
		t.Fatal("downstream --check passed with a stale conf.pb.go, want failure")
	}
	if !strings.Contains(stdout, "conf.pb.go is stale") {
		t.Errorf("check output lacks the stale-conf drift:\n%s", stdout)
	}
	if got := genReadFile(t, confPB); got != "// hand-edited\n" {
		t.Errorf("check rewrote conf.pb.go:\n%s", got)
	}
}
