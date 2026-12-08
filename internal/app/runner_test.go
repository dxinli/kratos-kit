package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNewRunnerRequestAndSteps(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	fake := &fakeRunner{t: t}

	_, stderr, code := runWith(t, fake, "new", "order-api", "--service")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	wantSteps := []string{"preflight", "conf", "api", "wire"}
	if !reflect.DeepEqual(fake.steps, wantSteps) {
		t.Fatalf("runner steps = %v, want %v", fake.steps, wantSteps)
	}
	want := RunRequest{
		ProjectRoot: root,
		Module:      "github.com/example/demo-project",
		Name:        "order-api",
		PascalName:  "OrderApi",
		ProtoPkg:    "order_api",
		EnvPrefix:   "ORDER_API",
		Layer:       layerService,
		AppDir:      "app/service/order-api",
		ConfPath:    "app/service/order-api/internal/conf",
		APIPath:     "api/order-api/v1",
	}
	for i, req := range fake.requests {
		if req != want {
			t.Errorf("request %d = %#v, want %#v", i, req, want)
		}
	}
}

func TestRunRequestIsLayerGeneric(t *testing.T) {
	data := newTemplateData("order-api", "github.com/example/demo-project", layerInterface, "demo-project", 9000, 8080)

	req := newRunRequest("/project", data)
	if req.Layer != layerInterface {
		t.Errorf("Layer = %q, want %q", req.Layer, layerInterface)
	}
	want := RunRequest{
		ProjectRoot: "/project",
		Module:      "github.com/example/demo-project",
		Name:        "order-api",
		PascalName:  "OrderApi",
		ProtoPkg:    "order_api",
		EnvPrefix:   "ORDER_API",
		Layer:       layerInterface,
		AppDir:      "app/interface/order-api",
		ConfPath:    "app/interface/order-api/internal/conf",
		APIPath:     "api/order-api/v1",
	}
	if req != want {
		t.Errorf("request = %#v, want %#v", req, want)
	}
}

func TestNewGeneratesArtifactsAndSummary(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	fake := &fakeRunner{t: t, writeArtifacts: true}

	stdout, stderr, code := runWith(t, fake, "new", "demo", "--service")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, root, "app/service/demo/internal/conf/conf.pb.go", "// conf\n")
	assertFile(t, root, "api/demo/v1/demo.pb.go", "// api\n")
	assertFile(t, root, "api/demo/v1/demo_grpc.pb.go", "// grpc\n")
	assertFile(t, root, "app/service/demo/cmd/wire_gen.go", "// wire\n")

	assertContains(t, stdout, "Artifacts:")
	assertContains(t, stdout, "app/service/demo/internal/conf/conf.pb.go")
	assertContains(t, stdout, "api/demo/v1/demo.pb.go")
	assertContains(t, stdout, "api/demo/v1/demo_grpc.pb.go")
	assertContains(t, stdout, "app/service/demo/cmd/wire_gen.go")
}

func TestNewRollsBackWhenRunnerFails(t *testing.T) {
	for _, step := range []string{"preflight", "conf", "api", "wire"} {
		t.Run(step, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			const bufgen = "version: v2\nplugins: []\n"
			const bufconfig = "version: v2\nplugins:\n  - local: protoc-gen-go\n    out: gen\n"
			writeFile(t, root, "buf.gen.yaml", bufgen)
			writeFile(t, root, "buf.gen.config.yaml", bufconfig)
			fake := &fakeRunner{t: t, failAt: step, writeArtifacts: true}

			_, stderr, code := runWith(t, fake, "new", "demo", "--service")
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			assertContains(t, stderr, "fake runner failed at "+step)

			for _, rel := range []string{
				"app",
				"api",
				"deploy",
				"app/service/demo",
				"api/demo",
				"deploy/compose/services/demo.yml",
			} {
				assertMissing(t, root, rel)
			}
			// Pre-existing project files and buf configs survive rollback.
			assertFile(t, root, "go.mod", "module github.com/example/demo-project\n\ngo 1.27.4\n")
			assertFile(t, root, "buf.gen.yaml", bufgen)
			assertFile(t, root, "buf.gen.config.yaml", bufconfig)

			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatalf("read project root: %v", err)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			want := []string{"buf.gen.config.yaml", "buf.gen.yaml", "go.mod"}
			if !reflect.DeepEqual(names, want) {
				t.Errorf("project root after rollback = %v, want %v", names, want)
			}
		})
	}
}

func TestExecRunnerInvokesProjectTools(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/fixture\n\ngo 1.27.4\n")
	bin, log := fakeTools(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TOOL_LOG", log)

	req := RunRequest{
		ProjectRoot: root,
		Name:        "demo",
		Layer:       layerService,
		AppDir:      "app/service/demo",
		ConfPath:    "app/service/demo/internal/conf",
		APIPath:     "api/demo/v1",
	}
	if err := os.MkdirAll(filepath.Join(root, "app", "service", "demo"), 0o755); err != nil {
		t.Fatalf("create app dir: %v", err)
	}
	runner := newExecRunner()
	if err := runner.Preflight(req); err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if err := runner.GenerateConf(req); err != nil {
		t.Fatalf("generate conf: %v", err)
	}
	if err := runner.GenerateAPI(req); err != nil {
		t.Fatalf("generate api: %v", err)
	}
	if err := runner.GenerateWire(req); err != nil {
		t.Fatalf("generate wire: %v", err)
	}

	appDir := filepath.Join(root, "app", "service", "demo")
	want := []string{
		"buf|" + root + "|generate --template buf.gen.config.yaml --path app/service/demo/internal/conf",
		"buf|" + root + "|generate --template buf.gen.yaml --path api/demo/v1",
		"wire|" + appDir + "|./cmd",
	}
	if got := toolCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("tool calls = %v, want %v", got, want)
	}
}

func TestExecRunnerPrefersGoToolWire(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", `module example.com/fixture

go 1.27.4

tool github.com/google/wire/cmd/wire
`)
	bin, log := fakeTools(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TOOL_LOG", log)

	req := RunRequest{ProjectRoot: root, AppDir: "app/service/demo"}
	if err := os.MkdirAll(filepath.Join(root, "app", "service", "demo"), 0o755); err != nil {
		t.Fatalf("create app dir: %v", err)
	}
	runner := newExecRunner()
	if err := runner.Preflight(req); err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if err := runner.GenerateWire(req); err != nil {
		t.Fatalf("generate wire: %v", err)
	}

	appDir := filepath.Join(root, "app", "service", "demo")
	want := []string{"go|" + appDir + "|tool wire ./cmd"}
	if got := toolCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("tool calls = %v, want %v", got, want)
	}
}

// fakeTools installs fake buf, wire and go executables that append their
// invocation to a log file, so the production runner's command lines are
// observable without installing the real tools.
func fakeTools(t *testing.T) (bin, log string) {
	t.Helper()
	bin = t.TempDir()
	log = filepath.Join(t.TempDir(), "calls.log")
	const body = `#!/bin/sh
printf '%s|%s|%s\n' "$(basename "$0")" "$PWD" "$*" >> "$FAKE_TOOL_LOG"
`
	for _, name := range []string{"buf", "wire", "go"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatalf("write fake %s: %v", name, err)
		}
	}
	return bin, log
}

func toolCalls(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("read tool log: %v", err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestCompileArtifactsFallsBackToExpectedPaths(t *testing.T) {
	root := t.TempDir()
	req := newRunRequest(root, newTemplateData("demo", "github.com/example/demo-project", layerService, "demo-project", 9000, 8080))

	got := compileArtifacts(root, req)
	want := []string{
		"app/service/demo/internal/conf/conf.pb.go",
		"api/demo/v1/demo.pb.go",
		"app/service/demo/cmd/wire_gen.go",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("artifacts = %v, want %v", got, want)
	}
}

func TestCompileArtifactsGlobsGeneratedAPIFiles(t *testing.T) {
	root := t.TempDir()
	req := newRunRequest(root, newTemplateData("demo", "github.com/example/demo-project", layerService, "demo-project", 9000, 8080))
	for _, name := range []string{"demo_grpc.pb.go", "demo.pb.go"} {
		writeFile(t, root, filepath.ToSlash(filepath.Join(req.APIPath, name)), "// generated\n")
	}
	writeFile(t, root, filepath.ToSlash(filepath.Join(req.APIPath, "notes.txt")), "keep\n")

	got := compileArtifacts(root, req)
	want := []string{
		"app/service/demo/internal/conf/conf.pb.go",
		"api/demo/v1/demo.pb.go",
		"api/demo/v1/demo_grpc.pb.go",
		"app/service/demo/cmd/wire_gen.go",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("artifacts = %v, want %v", got, want)
	}
}
