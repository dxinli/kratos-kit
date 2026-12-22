package init_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	projectinit "github.com/dxinli/kratos-kit/internal/command/project/init"
)

const metaHeader = `# kratos-kit 项目元数据：由 kratos-kit 唯一写入，人与 agent 只读，不要手工编辑。
# 本文件记录项目当前已生成的应用与已安装的组件；未登记的组件尚未安装。
# docs/ 描述当前项目文档（生成后在显式渲染时更新）；组件相关的目录、配置与规则仅在对应组件安装后适用。
# 查看现状：kratos-kit app list / kratos-kit app component list [<app>]
`

// runInit executes project init directly, mirroring the root's error
// handling: errors become exit code 1 and a single "Error:" line on stderr.
func runInit(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	if len(args) > 0 && args[0] == "init" {
		args = args[1:]
	}
	cmd := projectinit.NewCommand()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(&errOut, "Error: %v\n", err)
		code = 1
	}
	return out.String(), errOut.String(), code
}

// initProject builds the fixture an existing project init takes over: a
// go.mod plus one service and one interface app with configs and Compose
// fragments.
func initProject(t *testing.T) string {
	t.Helper()
	root := newTestProjectRoot(t, "example.com/xianke")

	writeFile(t, filepath.Join(root, "app", "service", "fulfillment", "configs", "config.yaml"),
		"server:\n  grpc:\n    address: \"127.0.0.1:9004\"\n")
	writeFile(t, filepath.Join(root, "app", "interface", "staff", "configs", "config.yaml"),
		"server:\n  http:\n    address: \"127.0.0.1:8081\"\n")
	writeFile(t, filepath.Join(root, "deploy", "compose", "services", "staff.yml"),
		"image: layout/staff\n")
	return root
}

// newTestProjectRoot creates a temporary project with a go.mod and changes
// the working directory to its root.
func newTestProjectRoot(t *testing.T, module string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module "+module+"\n\ngo 1.27.4\n")
	t.Chdir(root)
	return root
}

// mustWriteAppFile writes one file inside an existing app directory.
func mustWriteAppFile(t *testing.T, root, app, rel, content string) {
	t.Helper()
	writeFile(t, filepath.Join(root, "app", app, filepath.FromSlash(rel)), content)
}

func TestInitRegistersProjectAndApps(t *testing.T) {
	root := initProject(t)
	stdout, _, code := runInit(t, "init")
	if code != 0 {
		t.Fatalf("project init exit code = %d, want 0; stdout:\n%s", code, stdout)
	}

	want := metaHeader + `schema = 1

[project]
name = "xianke"
layout = "builtin"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "xianke/fulfillment"

[[app]]
name = "staff"
layer = "interface"
port = 8081
image = "layout/staff"
`
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	if got != want {
		t.Errorf("kratos-kit.toml =\n%s\nwant\n%s", got, want)
	}

	if !strings.Contains(stdout, "Project: xianke") || !strings.Contains(stdout, "Apps: 2") {
		t.Errorf("summary does not report the registration:\n%s", stdout)
	}
}

func TestInitDefaultsWhenConfigsAndComposeAreMissing(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/xianke\n\ngo 1.27.4\n")
	if err := os.MkdirAll(filepath.Join(root, "app", "service", "demo", "configs"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Chdir(root)

	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("project init exit code = %d, want 0", code)
	}
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	want := metaHeader + `schema = 1

[project]
name = "xianke"
layout = "builtin"

[[app]]
name = "demo"
layer = "service"
port = 9000
image = "xianke/demo"
`
	if got != want {
		t.Errorf("kratos-kit.toml =\n%s\nwant\n%s", got, want)
	}
}

func TestInitPinsLocalLayoutRelativeToProjectRoot(t *testing.T) {
	root := initProject(t)
	layout := t.TempDir()
	writeFile(t, filepath.Join(layout, "go.mod"), "module github.com/dxinli/layout\n\ngo 1.27.4\n")
	runGit(t, layout, "init", "-q")
	runGit(t, layout, "config", "user.email", "fixture@example.com")
	runGit(t, layout, "config", "user.name", "Fixture")
	runGit(t, layout, "add", "-A")
	runGit(t, layout, "commit", "-q", "-m", "fixture")

	if _, _, code := runInit(t, "init", "--layout", layout); code != 0 {
		t.Fatalf("project init --layout exit code = %d, want 0", code)
	}
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	if !strings.Contains(got, "layout = \"") || !strings.Contains(got, "layout = \"../") {
		t.Errorf("local layout not recorded relative to the project root:\n%s", got)
	}
	if strings.Contains(got, "ref =") || strings.Contains(got, "commit =") {
		t.Errorf("local layout recorded ref/commit:\n%s", got)
	}
}

func TestInitRefusesExistingMetadata(t *testing.T) {
	root := initProject(t)
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}
	_, stderr, code := runInit(t, "init")
	if code == 0 {
		t.Fatal("second init succeeded, want refusal")
	}
	if !strings.Contains(stderr, "already exists") {
		t.Errorf("stderr = %q, want an already-exists refusal", stderr)
	}
	data, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if !bytes.Equal(data, []byte(mustRead(t, filepath.Join(root, "kratos-kit.toml")))) {
		t.Fatal("metadata changed on re-init")
	}
}

// TestInitReconcileAddsMissingAppEntry covers the recovery path for a deleted
// [[app]] entry: the directory is still there, so reconcile re-adds it while
// keeping every existing entry.
func TestInitReconcileAddsMissingAppEntry(t *testing.T) {
	root := initProject(t)
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}
	writeFile(t, filepath.Join(root, "app", "service", "orders", "configs", "config.yaml"),
		"server:\n  grpc:\n    address: \"127.0.0.1:9010\"\n")

	stdout, _, code := runInit(t, "init", "--reconcile")
	if code != 0 {
		t.Fatalf("project init --reconcile exit code = %d, want 0; stdout:\n%s", code, stdout)
	}
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	for _, want := range []string{`name = "orders"`, "port = 9010", `image = "xianke/orders"`, `name = "fulfillment"`, "port = 9004"} {
		if !strings.Contains(got, want) {
			t.Errorf("kratos-kit.toml missing %q:\n%s", want, got)
		}
	}
	if !strings.Contains(stdout, "Reconcile: registered orders") {
		t.Errorf("summary does not name the added app:\n%s", stdout)
	}
}

// TestInitReconcilePreservesExistingEntries proves reconcile is additive: it
// neither rewrites existing app values nor drops recorded components, and an
// idle reconcile leaves the file byte-identical.
func TestInitReconcilePreservesExistingEntries(t *testing.T) {
	root := initProject(t)
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}
	metaPath := filepath.Join(root, "kratos-kit.toml")
	rec := mustRead(t, metaPath)
	rec = strings.Replace(rec, "port = 9004", "port = 9999", 1)
	rec = strings.Replace(rec, `image = "xianke/fulfillment"`, `image = "custom/fulfillment"`, 1)
	rec += "\n[[app.component]]\nname = \"postgres\"\nsource = \"embedded\"\n"
	writeFile(t, metaPath, rec)

	writeFile(t, filepath.Join(root, "app", "service", "orders", "main.go"), "package main\n")
	if _, _, code := runInit(t, "init", "--reconcile"); code != 0 {
		t.Fatalf("reconcile exit code = %d, want 0", code)
	}
	after := mustRead(t, metaPath)
	if !strings.Contains(after, "port = 9999") || !strings.Contains(after, `image = "custom/fulfillment"`) {
		t.Errorf("reconcile overwrote existing app values:\n%s", after)
	}
	if !strings.Contains(after, `name = "postgres"`) {
		t.Errorf("reconcile dropped the recorded component:\n%s", after)
	}

	stdout, _, code := runInit(t, "init", "--reconcile")
	if code != 0 {
		t.Fatalf("second reconcile exit code = %d, want 0", code)
	}
	if idle := mustRead(t, metaPath); idle != after {
		t.Errorf("idle reconcile rewrote the registry:\n%s\n--- vs ---\n%s", after, idle)
	}
	if !strings.Contains(stdout, "no missing app entries") {
		t.Errorf("summary does not report an idle reconcile:\n%s", stdout)
	}
}

func TestInitReconcileRequiresExistingRegistry(t *testing.T) {
	root := initProject(t)
	_, stderr, code := runInit(t, "init", "--reconcile")
	if code == 0 {
		t.Fatal("reconcile without a registry succeeded, want an error")
	}
	if !strings.Contains(stderr, "does not exist") {
		t.Errorf("stderr = %q, want a missing-registry hint", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "kratos-kit.toml")); err == nil {
		t.Fatal("reconcile without a registry wrote metadata")
	}
}

func TestInitReconcileRejectsLayoutFlags(t *testing.T) {
	root := initProject(t)
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}
	before := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	_, stderr, code := runInit(t, "init", "--reconcile", "--layout", filepath.Join(root, "layout"))
	if code == 0 {
		t.Fatal("reconcile with --layout succeeded, want an error")
	}
	if !strings.Contains(stderr, "--layout") {
		t.Errorf("stderr = %q, want a --layout refusal", stderr)
	}
	if after := mustRead(t, filepath.Join(root, "kratos-kit.toml")); after != before {
		t.Errorf("rejected reconcile rewrote the registry:\n%s", after)
	}
}

func TestInitReconcileRejectsLayerChange(t *testing.T) {
	root := initProject(t)
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}
	before := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	writeFile(t, filepath.Join(root, "app", "interface", "fulfillment", "main.go"), "package main\n")

	_, stderr, code := runInit(t, "init", "--reconcile")
	if code == 0 {
		t.Fatal("reconcile with a layer conflict succeeded, want an error")
	}
	if !strings.Contains(stderr, "registered as service") {
		t.Errorf("stderr = %q, want the layer conflict named", stderr)
	}
	if after := mustRead(t, filepath.Join(root, "kratos-kit.toml")); after != before {
		t.Errorf("rejected reconcile rewrote the registry:\n%s", after)
	}
}

func TestInitRejectsRefWithBuiltinLayout(t *testing.T) {
	root := initProject(t)
	_, stderr, code := runInit(t, "init", "--ref", "main")
	if code == 0 {
		t.Fatal("init with --ref and no --layout succeeded, want an error")
	}
	if !strings.Contains(stderr, "--ref") {
		t.Errorf("stderr = %q, want a --ref refusal", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "kratos-kit.toml")); err == nil {
		t.Fatal("metadata written despite the built-in layout --ref refusal")
	}
}

func TestInitRejectsInvalidAppDirectory(t *testing.T) {
	root := initProject(t)
	writeFile(t, filepath.Join(root, "app", "service", "BadName"), "")
	_ = os.Remove(filepath.Join(root, "app", "service", "BadName"))
	if err := os.MkdirAll(filepath.Join(root, "app", "service", "BadName"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	_, stderr, code := runInit(t, "init")
	if code == 0 {
		t.Fatal("init with an invalid app directory succeeded, want an error")
	}
	if !strings.Contains(stderr, "BadName") {
		t.Errorf("stderr = %q, want the invalid name mentioned", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "kratos-kit.toml")); err == nil {
		t.Fatal("metadata written despite the invalid app directory")
	}
}

func TestInitRequiresProjectRoot(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	_, stderr, code := runInit(t, "init")
	if code == 0 {
		t.Fatal("init outside a project succeeded, want an error")
	}
	if !strings.Contains(stderr, "go.mod") {
		t.Errorf("stderr = %q, want a go.mod hint", stderr)
	}
}

func TestInitIdempotentReinitIsByteIdentical(t *testing.T) {
	root := initProject(t)
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}
	first := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	if err := os.Remove(filepath.Join(root, "kratos-kit.toml")); err != nil {
		t.Fatalf("remove metadata: %v", err)
	}
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("second init exit code = %d, want 0", code)
	}
	second := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	if first != second {
		t.Fatalf("re-init is not byte-identical:\n%s\n--- vs ---\n%s", first, second)
	}
}

func TestInitLeavesCodeUntouched(t *testing.T) {
	root := initProject(t)
	mustWriteAppFile(t, root, "service/fulfillment", "main.go", "package main\n")
	before := mustRead(t, filepath.Join(root, "app", "service", "fulfillment", "main.go"))
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("project init exit code = %d, want 0", code)
	}
	if after := mustRead(t, filepath.Join(root, "app", "service", "fulfillment", "main.go")); after != before {
		t.Errorf("project init modified app code:\n%s", after)
	}
}

func TestInitRegistersAdminApp(t *testing.T) {
	root := newTestProjectRoot(t, "example.com/xianke")
	writeFile(t, filepath.Join(root, "app", "admin", "ops", "configs", "config.yaml"),
		"server:\n  grpc:\n    address: \"127.0.0.1:9006\"\n")
	writeFile(t, filepath.Join(root, "deploy", "compose", "services", "ops.yml"),
		"image: layout/ops\n")

	if _, stderr, code := runInit(t, "init"); code != 0 {
		t.Fatalf("project init exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	want := metaHeader + `schema = 1

[project]
name = "xianke"
layout = "builtin"

[[app]]
name = "ops"
layer = "admin"
port = 9006
image = "layout/ops"
`
	if got != want {
		t.Errorf("kratos-kit.toml =\n%s\nwant\n%s", got, want)
	}
}

// TestInitReconcilePreservesPresetFields pins that reconcile preserves the
// project entry's optional preset source fields while adding missing apps.
func TestInitReconcilePreservesPresetFields(t *testing.T) {
	root := initProject(t)
	writeFile(t, filepath.Join(root, "kratos-kit.toml"), `schema = 1

[project]
name = "xianke"
layout = "builtin"
preset = "default"
`)
	stdout, stderr, code := runInit(t, "init", "--reconcile")
	if code != 0 {
		t.Fatalf("reconcile exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	for _, want := range []string{
		`name = "xianke"`,
		`layout = "builtin"`,
		`preset = "default"`,
		`name = "fulfillment"`,
		`name = "staff"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("metadata lacks %q after reconcile:\n%s", want, got)
		}
	}
	if strings.Contains(got, "preset_ref") || strings.Contains(got, "preset_commit") {
		t.Errorf("reconcile invented preset ref/commit fields:\n%s", got)
	}
}
