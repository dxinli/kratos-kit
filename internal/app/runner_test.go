package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestNewRunnerRequestAndSteps pins the paths the runner receives for each
// layer: the layers share the same project-level templates and --path rules,
// only the app directory and conf path differ.
func TestNewRunnerRequestAndSteps(t *testing.T) {
	cases := []struct {
		layer    string
		appDir   string
		confPath string
		port     string
	}{
		{
			layer:    layerService,
			appDir:   "app/service/order-api",
			confPath: "app/service/order-api/internal/conf",
			port:     "9000",
		},
		{
			layer:    layerInterface,
			appDir:   "app/interface/order-api",
			confPath: "app/interface/order-api/internal/conf",
			port:     "8080",
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			fake := &fakeRunner{t: t}

			stdout, stderr, code := runWith(t, fake, "new", "order-api", "--"+tc.layer)
			if code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			wantSteps := []string{"preflight", "conf", "api", "wire"}
			if !reflect.DeepEqual(fake.steps, wantSteps) {
				t.Fatalf("runner steps = %v, want %v", fake.steps, wantSteps)
			}
			want := RunRequest{
				ProjectRoot: root,
				appIdentity: appIdentity{
					Module:     "github.com/example/demo-project",
					Name:       "order-api",
					PascalName: "OrderApi",
					ProtoPkg:   "order_api",
					EnvPrefix:  "ORDER_API",
					Layer:      tc.layer,
				},
				AppDir:   tc.appDir,
				ConfPath: tc.confPath,
				APIPath:  "api/order-api/v1",
			}
			for i, req := range fake.requests {
				if req != want {
					t.Errorf("request %d = %#v, want %#v", i, req, want)
				}
			}
			assertContains(t, stdout, "Layer: "+tc.layer)
			assertContains(t, stdout, "Port: "+tc.port)
		})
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
		appIdentity: appIdentity{
			Module:     "github.com/example/demo-project",
			Name:       "order-api",
			PascalName: "OrderApi",
			ProtoPkg:   "order_api",
			EnvPrefix:  "ORDER_API",
			Layer:      layerInterface,
		},
		AppDir:   "app/interface/order-api",
		ConfPath: "app/interface/order-api/internal/conf",
		APIPath:  "api/order-api/v1",
	}
	if req != want {
		t.Errorf("request = %#v, want %#v", req, want)
	}
}

// TestNewGeneratesArtifactsAndSummary covers both layers: the runner writes the
// same conf and wire artifacts, while the API transport file differs.
func TestNewGeneratesArtifactsAndSummary(t *testing.T) {
	cases := []struct {
		layer     string
		appDir    string
		transport string
		content   string
		port      string
	}{
		{
			layer:     layerService,
			appDir:    "app/service/demo",
			transport: "demo_grpc.pb.go",
			content:   "// grpc\n",
			port:      "9000",
		},
		{
			layer:     layerInterface,
			appDir:    "app/interface/demo",
			transport: "demo_http.pb.go",
			content:   "// http\n",
			port:      "8080",
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			fake := &fakeRunner{t: t, writeArtifacts: true}

			stdout, stderr, code := runWith(t, fake, "new", "demo", "--"+tc.layer)
			if code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			confArtifact := tc.appDir + "/internal/conf/conf.pb.go"
			wireArtifact := tc.appDir + "/cmd/wire_gen.go"
			transportArtifact := "api/demo/v1/" + tc.transport
			assertFile(t, root, confArtifact, "// conf\n")
			assertFile(t, root, "api/demo/v1/demo.pb.go", "// api\n")
			assertFile(t, root, transportArtifact, tc.content)
			assertFile(t, root, wireArtifact, "// wire\n")

			assertContains(t, stdout, "Port: "+tc.port)
			assertContains(t, stdout, "Artifacts:")
			for _, artifact := range []string{
				confArtifact,
				"api/demo/v1/demo.pb.go",
				transportArtifact,
				wireArtifact,
			} {
				assertContains(t, stdout, artifact)
			}

			if tc.layer == layerInterface {
				// The interface unit has no Clients config, sqlc schema or
				// migrations; those belong to gen data and never appear in app new.
				confProto := mustRead(t, filepath.Join(root, "app", "interface", "demo", "internal", "conf", "conf.proto"))
				assertNotContains(t, confProto, "Clients")
				config := mustRead(t, filepath.Join(root, "app", "interface", "demo", "configs", "config.yaml"))
				assertNotContains(t, config, "clients:")
				assertMissing(t, root, "app/interface/demo/sqlc.yaml")
				assertMissing(t, root, "app/interface/demo/internal/data/queries")
				assertMissing(t, root, "app/interface/demo/migrations")
				return
			}
			assertEmptyDir(t, root, "app/service/demo/migrations")
		})
	}
}

// TestNewRollsBackWhenRunnerFails covers every generation step for both layers,
// including preflight, which must fail before any file is written. A
// pre-existing sibling app of the other layer proves rollback only removes this
// run's output.
func TestNewRollsBackWhenRunnerFails(t *testing.T) {
	for _, layer := range []string{layerService, layerInterface} {
		sibling := layerInterface
		if layer == layerInterface {
			sibling = layerService
		}
		t.Run(layer, func(t *testing.T) {
			for _, step := range []string{"preflight", "conf", "api", "wire"} {
				t.Run(step, func(t *testing.T) {
					root := newTestProject(t, "github.com/example/demo-project")
					const bufgen = "version: v2\nplugins: []\n"
					const bufconfig = "version: v2\nplugins:\n  - local: protoc-gen-go\n    out: gen\n"
					writeFile(t, root, "buf.gen.yaml", bufgen)
					writeFile(t, root, "buf.gen.config.yaml", bufconfig)
					writeFile(t, root, "app/"+sibling+"/other/Makefile", "include Makefile.svc\n")
					writeFile(t, root, "deploy/compose/services/other.yml", "services: {}\n")
					fake := &fakeRunner{t: t, failAt: step, writeArtifacts: true}

					_, stderr, code := runWith(t, fake, "new", "demo", "--"+layer)
					if code == 0 {
						t.Fatal("exit code = 0, want failure")
					}
					assertContains(t, stderr, "fake runner failed at "+step)

					for _, rel := range []string{
						"app/" + layer,
						"app/" + layer + "/demo",
						"api",
						"api/demo",
						"deploy/compose/services/demo.yml",
					} {
						assertMissing(t, root, rel)
					}
					// Pre-existing project files and unrelated units survive rollback.
					assertFile(t, root, "go.mod", "module github.com/example/demo-project\n\ngo 1.27.4\n")
					assertFile(t, root, "buf.gen.yaml", bufgen)
					assertFile(t, root, "buf.gen.config.yaml", bufconfig)
					assertFile(t, root, "app/"+sibling+"/other/Makefile", "include Makefile.svc\n")
					assertFile(t, root, "deploy/compose/services/other.yml", "services: {}\n")
				})
			}
		})
	}
}

// TestExecRunnerInvokesProjectTools proves both layers use the same
// project-level buf templates; only the app/conf/API paths differ.
func TestExecRunnerInvokesProjectTools(t *testing.T) {
	cases := []struct {
		layer   string
		appDir  string
		conf    string
		apiPath string
	}{
		{
			layer:   layerService,
			appDir:  "app/service/demo",
			conf:    "app/service/demo/internal/conf",
			apiPath: "api/demo/v1",
		},
		{
			layer:   layerInterface,
			appDir:  "app/interface/demo",
			conf:    "app/interface/demo/internal/conf",
			apiPath: "api/demo/v1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "go.mod", "module example.com/fixture\n\ngo 1.27.4\n")
			bin, log := fakeTools(t)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("FAKE_TOOL_LOG", log)

			req := RunRequest{
				ProjectRoot: root,
				appIdentity: appIdentity{Name: "demo", Layer: tc.layer},
				AppDir:      tc.appDir,
				ConfPath:    tc.conf,
				APIPath:     tc.apiPath,
			}
			if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(tc.appDir)), 0o755); err != nil {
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

			appDir := filepath.Join(root, filepath.FromSlash(tc.appDir))
			want := []string{
				"buf|" + root + "|generate --template buf.gen.config.yaml --path " + tc.conf,
				"buf|" + root + "|generate --template buf.gen.yaml --path " + tc.apiPath,
				"wire|" + appDir + "|./cmd",
			}
			if got := toolCalls(t, log); !reflect.DeepEqual(got, want) {
				t.Errorf("tool calls = %v, want %v", got, want)
			}
		})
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
	want := []string{
		"go|" + root + "|tool -n wire",
		"go|" + appDir + "|tool wire ./cmd",
	}
	if got := toolCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("tool calls = %v, want %v", got, want)
	}
}

// TestExecRunnerPreflightFailsWhenGoToolWireUnresolvable pins the preflight
// guarantee: an uncached or broken go.mod tool directive fails before any
// source file is written, not in GenerateWire.
func TestExecRunnerPreflightFailsWhenGoToolWireUnresolvable(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", `module example.com/fixture

go 1.27.4

tool github.com/google/wire/cmd/wire
`)
	bin := t.TempDir()
	const okBody = "#!/bin/sh\nexit 0\n"
	const failBody = "#!/bin/sh\necho 'go: no such tool \"wire\"' >&2\nexit 2\n"
	if err := os.WriteFile(filepath.Join(bin, "buf"), []byte(okBody), 0o755); err != nil {
		t.Fatalf("write fake buf: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(failBody), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}
	t.Setenv("PATH", bin)

	runner := newExecRunner()
	err := runner.Preflight(RunRequest{ProjectRoot: root})
	if err == nil {
		t.Fatal("preflight succeeded, want an unresolvable wire error")
	}
	if !strings.Contains(err.Error(), "go tool -n wire") {
		t.Errorf("error = %v, want it to name the failed probe", err)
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
