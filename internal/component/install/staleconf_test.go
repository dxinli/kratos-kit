package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// confRegenRunner is the recording runner with a synthetic conf artifact: the
// shared stale-conf check regenerates into a temp tree, and this runner writes
// canonical bytes there.
type confRegenRunner struct {
	*recordingRunner
	content string
}

func (f *confRegenRunner) GenerateConf(req tool.Request) error {
	path := filepath.Join(req.ProjectRoot, filepath.FromSlash(filepath.Join(req.AppDir, "internal", "conf", "conf.pb.go")))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(f.content), 0o644)
}

// TestInstallCheckDetectsStaleConf proves app component add --check shares the
// stale-conf artifact check: a checked-in conf.pb.go that the proto does not
// regenerate to is drift, reported without writing.
func TestInstallCheckDetectsStaleConf(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("install: %v", err)
	}
	confPB := filepath.Join(root, "app", "service", "fulfillment", "internal", "conf", "conf.pb.go")
	writeFixtureFile(t, root, "app/service/fulfillment/internal/conf/conf.pb.go", "// hand-edited\n")

	var out strings.Builder
	opts := installOptions(root, "fulfillment", &confRegenRunner{recordingRunner: &recordingRunner{t: t}, content: "// canonical\n"}, "postgres")
	opts.Check = true
	opts.Stdout = &out
	err := Run(opts)
	if err == nil {
		t.Fatalf("check passed with a stale conf.pb.go, want failure")
	}
	if !strings.Contains(out.String(), "conf.pb.go is stale") {
		t.Errorf("check output lacks the stale-conf drift:\n%s", out.String())
	}
	if got := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.pb.go"); got != "// hand-edited\n" {
		t.Errorf("check rewrote conf.pb.go:\n%s", got)
	}
	if _, statErr := os.Stat(confPB); statErr != nil {
		t.Errorf("conf.pb.go disappeared: %v", statErr)
	}
}
