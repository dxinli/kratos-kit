package new

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dxinli/kratos-kit/internal/tool"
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
			layer:    layerAdmin,
			appDir:   "app/admin/order-api",
			confPath: "app/admin/order-api/internal/conf",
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
			fake := &fakeToolRunner{t: t}

			stdout, stderr, code := runWith(t, fake, "new", "order-api", "--"+tc.layer)
			if code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}

			wantSteps := []string{"preflight", "conf", "api", "tidy", "wire"}
			if !reflect.DeepEqual(fake.steps, wantSteps) {
				t.Fatalf("runner steps = %v, want %v", fake.steps, wantSteps)
			}
			want := tool.Request{
				ProjectRoot: root,
				AppDir:      tc.appDir,
				ConfPath:    tc.confPath,
				APIPath:     "api/order-api/v1",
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

func TestToolRequestIsLayerGeneric(t *testing.T) {
	data := newTemplateData("order-api", "github.com/example/demo-project", layerInterface, "demo-project", 9000, 8080, "1.27")

	req := newRunRequest("/project", data)
	if req.AppDir != "app/interface/order-api" {
		t.Errorf("AppDir = %q, want app/interface/order-api", req.AppDir)
	}
	want := tool.Request{
		ProjectRoot: "/project",
		AppDir:      "app/interface/order-api",
		ConfPath:    "app/interface/order-api/internal/conf",
		APIPath:     "api/order-api/v1",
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
			layer:     layerAdmin,
			appDir:    "app/admin/demo",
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
			fake := &fakeToolRunner{t: t, writeArtifacts: true}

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
				assertNotContains(t, confProto, "message Clients")
				assertNotContains(t, confProto, "Clients clients = ")
				config := mustRead(t, filepath.Join(root, "app", "interface", "demo", "configs", "config.yaml"))
				assertNotContains(t, config, "clients:")
				assertMissing(t, root, "app/interface/demo/sqlc.yaml")
				assertMissing(t, root, "app/interface/demo/internal/data/queries")
				assertMissing(t, root, "app/interface/demo/migrations")
				return
			}
			assertMissing(t, root, tc.appDir+"/migrations")
		})
	}
}

// TestNewRollsBackWhenRunnerFails covers every generation step for both layers,
// including preflight, which must fail before any file is written. A
// pre-existing sibling app of the other layer proves rollback only removes this
// run's output.
func TestNewRollsBackWhenRunnerFails(t *testing.T) {
	layers := []string{layerService, layerAdmin, layerInterface}
	for i, layer := range layers {
		sibling := layers[(i+1)%len(layers)]
		t.Run(layer, func(t *testing.T) {
			for _, step := range []string{"preflight", "conf", "api", "tidy", "wire"} {
				t.Run(step, func(t *testing.T) {
					root := newTestProject(t, "github.com/example/demo-project")
					const bufgen = "version: v2\nplugins: []\n"
					const bufconfig = "version: v2\nplugins:\n  - local: protoc-gen-go\n    out: gen\n"
					writeFile(t, root, "buf.gen.yaml", bufgen)
					writeFile(t, root, "buf.gen.config.yaml", bufconfig)
					writeFile(t, root, "app/"+sibling+"/other/Makefile", "include Makefile.svc\n")
					writeFile(t, root, "deploy/compose/services/other.yml", "services: {}\n")
					fake := &fakeToolRunner{t: t, failAt: step, writeArtifacts: true}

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

func TestCompileArtifactsFallsBackToExpectedPaths(t *testing.T) {
	root := t.TempDir()
	req := newRunRequest(root, newTemplateData("demo", "github.com/example/demo-project", layerService, "demo-project", 9000, 8080, "1.27"))

	got := compileArtifacts(root, req, "demo")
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
	req := newRunRequest(root, newTemplateData("demo", "github.com/example/demo-project", layerService, "demo-project", 9000, 8080, "1.27"))
	for _, name := range []string{"demo_grpc.pb.go", "demo.pb.go"} {
		writeFile(t, root, filepath.ToSlash(filepath.Join(req.APIPath, name)), "// generated\n")
	}
	writeFile(t, root, filepath.ToSlash(filepath.Join(req.APIPath, "notes.txt")), "keep\n")

	got := compileArtifacts(root, req, "demo")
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

// TestFakeToolRunnerRecordsToolCalls proves the fake seam records the tool
// invocation sequence a command performs, without real buf, wire or sqlc.
func TestFakeToolRunnerRecordsToolCalls(t *testing.T) {
	root := t.TempDir()
	req := tool.Request{ProjectRoot: root, AppDir: "app/service/demo", APIPath: "api/demo/v1"}
	fake := &fakeToolRunner{t: t}
	for _, step := range []string{"preflight", "conf", "api", "wire", "schema", "tidy", "build"} {
		if err := fake.run(step, req); err != nil {
			t.Fatalf("step %s: %v", step, err)
		}
	}
	want := []string{"preflight", "conf", "api", "wire", "schema", "tidy", "build"}
	if !reflect.DeepEqual(fake.steps, want) {
		t.Fatalf("steps = %v, want %v", fake.steps, want)
	}
	if len(fake.requests) != len(want) {
		t.Fatalf("requests = %d, want %d", len(fake.requests), len(want))
	}
}

// TestFakeToolRunnerFailsAtStep pins the fail-at hook future install commands
// use to roll back a whole run.
func TestFakeToolRunnerFailsAtStep(t *testing.T) {
	root := t.TempDir()
	req := tool.Request{ProjectRoot: root}
	fake := &fakeToolRunner{t: t, failAt: "tidy"}
	if err := fake.Preflight(req); err != nil {
		t.Fatalf("preflight: %v", err)
	}
	err := fake.Tidy(req)
	if err == nil {
		t.Fatal("tidy succeeded, want failure")
	}
	assertContains(t, err.Error(), "fake runner failed at tidy")
}
