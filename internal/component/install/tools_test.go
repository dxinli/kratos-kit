package install

import (
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

func TestMergeModulesShareOneVersionAndToolList(t *testing.T) {
	manifests := []component.Manifest{
		{
			Name: "a",
			Modules: []component.Module{{
				Path:    "github.com/example/lib",
				Default: "v1.2.0",
				Min:     "v1.1.0",
				Tools:   []string{"github.com/example/lib/cmd/second"},
			}},
		},
		{
			Name: "b",
			Modules: []component.Module{{
				Path:    "github.com/example/lib",
				Default: "v1.4.0",
				Min:     "v1.3.0",
				Tools:   []string{"github.com/example/lib/cmd/first", "github.com/example/lib/cmd/second"},
			}},
		},
	}
	merged := mergeModules(manifests)
	if len(merged) != 1 {
		t.Fatalf("merged modules = %#v, want one entry", merged)
	}
	got := merged[0]
	if got.defaultVer != "v1.4.0" || got.min != "v1.3.0" {
		t.Errorf("merged versions = default %s min %s, want v1.4.0 / v1.3.0", got.defaultVer, got.min)
	}
	if len(got.tools) != 2 || got.tools[0] != "github.com/example/lib/cmd/first" || got.tools[1] != "github.com/example/lib/cmd/second" {
		t.Errorf("merged tools = %v, want sorted unique list", got.tools)
	}
}

func TestMiseToolPolicy(t *testing.T) {
	manifests := []component.Manifest{{
		Name: "lint",
		Tools: []component.Tool{{
			Name:    "shellcheck",
			Manager: "mise",
			Spec:    "aqua:koalaman/shellcheck",
			Default: "0.12.0",
			Min:     "0.10.0",
		}},
	}}

	t.Run("missing adds exact backend key", func(t *testing.T) {
		root := newFixtureApp(t, "fulfillment")
		r := &run{root: root}
		ch := &changes{}
		if err := r.depChanges(manifests, ch); err != nil {
			t.Fatalf("depChanges: %v", err)
		}
		if !hasAddedDep(ch, "mise.toml", "aqua:koalaman/shellcheck") {
			t.Fatalf("plan = %#v, want added mise tool entry", ch.entries)
		}
		if err := r.writeMiseTools(ch); err != nil {
			t.Fatalf("writeMiseTools: %v", err)
		}
		got := mustRead(t, root, "mise.toml")
		if !strings.Contains(got, `"aqua:koalaman/shellcheck" = "0.12.0"`) {
			t.Errorf("mise.toml lacks the backend-qualified entry:\n%s", got)
		}
	})

	t.Run("existing version is kept", func(t *testing.T) {
		root := newFixtureApp(t, "fulfillment")
		writeFixtureFile(t, root, "mise.toml", "[tools]\n\"aqua:koalaman/shellcheck\" = \"0.11.0\"\n")
		r := &run{root: root}
		ch := &changes{}
		if err := r.depChanges(manifests, ch); err != nil {
			t.Fatalf("depChanges: %v", err)
		}
		if hasAddedDep(ch, "mise.toml", "aqua:koalaman/shellcheck") {
			t.Fatalf("plan rewrites existing mise tool entry: %#v", ch.entries)
		}
	})

	t.Run("below min errors", func(t *testing.T) {
		root := newFixtureApp(t, "fulfillment")
		writeFixtureFile(t, root, "mise.toml", "[tools]\n\"aqua:koalaman/shellcheck\" = \"0.9.0\"\n")
		r := &run{root: root}
		err := r.depChanges(manifests, &changes{})
		if err == nil || !strings.Contains(err.Error(), "aqua:koalaman/shellcheck") {
			t.Fatalf("depChanges error = %v, want a min-version error naming the tool", err)
		}
	})
}

func hasAddedDep(ch *changes, kind, path string) bool {
	for _, entry := range ch.entries {
		if entry.kind == changeDep && entry.Dep != nil && entry.Dep.Kind == kind && entry.Dep.Path == path && entry.Dep.Added {
			return true
		}
	}
	return false
}

func TestSqlcToolsDryRunAndCheck(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	var out strings.Builder
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")
	opts.DryRun = true
	opts.Stdout = &out
	if err := Run(opts); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	for _, want := range []string{
		"add go.mod github.com/sqlc-dev/sqlc",
		"add go.mod tool github.com/sqlc-dev/sqlc/cmd/sqlc",
		"add go.mod github.com/pressly/goose/v3",
		"add go.mod tool github.com/pressly/goose/v3/cmd/goose",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry-run plan lacks %q:\n%s", want, out.String())
		}
	}
	if goMod := mustRead(t, root, "go.mod"); strings.Contains(goMod, "sqlc") {
		t.Errorf("dry run wrote go.mod:\n%s", goMod)
	}

	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")); err != nil {
		t.Fatalf("install sqlc: %v", err)
	}
	checkOpts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")
	checkOpts.Check = true
	var checkOut strings.Builder
	checkOpts.Stdout = &checkOut
	if err := Run(checkOpts); err != nil {
		t.Fatalf("check after install: %v\n%s", err, checkOut.String())
	}

	// Drop the goose tool directive: check must report the missing tool.
	goMod := mustRead(t, root, "go.mod")
	edited := strings.Replace(goMod, "\tgithub.com/pressly/goose/v3/cmd/goose\n", "", 1)
	if edited == goMod {
		t.Fatalf("failed to remove goose tool directive from:\n%s", goMod)
	}
	writeFixtureFile(t, root, "go.mod", edited)
	checkOut.Reset()
	if err := Run(checkOpts); err == nil {
		t.Fatal("check passed without the goose tool directive, want drift")
	}
	if !strings.Contains(checkOut.String(), "go.mod tool github.com/pressly/goose/v3/cmd/goose") {
		t.Errorf("check output lacks the missing-tool drift:\n%s", checkOut.String())
	}
}
