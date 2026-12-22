package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

const repoIsolationFixture = `package biz

import (
	"context"
)

// Store 是表 stores 的领域结构。
type Store struct {
	ID   int64
	Name string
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

func runRootAt(t *testing.T, fake *fakeToolRunner, args ...string) (string, string, int) {
	t.Helper()
	if fake == nil {
		fake = &fakeToolRunner{}
	}
	var stdout, stderr bytes.Buffer
	code := executeWith(args, &stdout, &stderr, Deps{
		ToolRunner: fake,
		Catalog:    &component.EmbeddedCatalog{},
	})
	return stdout.String(), stderr.String(), code
}

func TestGenerationCommandsLeaveDocsUntouched(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	t.Chdir(target)

	// app new
	before := docsFingerprint(t, target)
	_, stderr, code := runRootAt(t, &fakeToolRunner{writeArtifacts: true},
		"app", "new", "gate", "--interface", "--http-port", "8081", "--image-prefix", "xianke")
	if code != 0 {
		t.Fatalf("app new exit = %d; stderr:\n%s", code, stderr)
	}
	if got := docsFingerprint(t, target); got != before {
		t.Errorf("app new modified docs")
	}

	// app component add
	before = docsFingerprint(t, target)
	_, stderr, code = runRootAt(t, &fakeToolRunner{writeArtifacts: true},
		"app", "component", "add", "gate", "logging")
	if code != 0 {
		t.Fatalf("app component add exit = %d; stderr:\n%s", code, stderr)
	}
	if got := docsFingerprint(t, target); got != before {
		t.Errorf("app component add modified docs")
	}

	// gen proto / gen api / gen data operate on code and metadata only.
	writeMainFixture(t, target, "app/service/fulfillment/internal/biz/repo.go", repoIsolationFixture)
	before = docsFingerprint(t, target)
	_, stderr, code = runRootAt(t, &fakeToolRunner{writeArtifacts: true}, "gen", "proto", "fulfillment", "--all")
	if code != 0 {
		t.Fatalf("gen proto exit = %d; stderr:\n%s", code, stderr)
	}
	if got := docsFingerprint(t, target); got != before {
		t.Errorf("gen proto modified docs")
	}

	before = docsFingerprint(t, target)
	stdout, stderr, code := runRootAt(t, &fakeToolRunner{writeArtifacts: true}, "gen", "api", "fulfillment", "--all")
	if code == 0 {
		if got := docsFingerprint(t, target); got != before {
			t.Errorf("gen api modified docs")
		}
	} else {
		// Even a failing generation command must not touch docs.
		if got := docsFingerprint(t, target); got != before {
			t.Errorf("failed gen api modified docs:\nstdout:%s\nstderr:%s", stdout, stderr)
		}
	}

	before = docsFingerprint(t, target)
	stdout, stderr, code = runRootAt(t, &fakeToolRunner{writeArtifacts: true}, "gen", "data", "fulfillment", "--all")
	if got := docsFingerprint(t, target); got != before {
		t.Errorf("gen data modified docs:\nstdout:%s\nstderr:%s", stdout, stderr)
	}
	_ = code
}

func TestConsumerCustomDocsDoNotAffectKitCommands(t *testing.T) {
	base := t.TempDir()
	target := createDocProject(t, base, false)
	t.Chdir(target)

	writeMainFixture(t, target, "docs/spec/data-model.md", "# custom data model\n\nfree-form consumer spec with invalid TOML: [\n")
	writeMainFixture(t, target, "docs/adr/9999-custom.md", "---\nthis: is not a valid ADR frontmatter\n---\n\nconsumer ADR body\n")

	// app list --check scope stays structural code/metadata only.
	stdout, stderr, code := runRootAt(t, nil, "app", "list", "--check")
	if code != 0 {
		t.Fatalf("app list --check exit = %d; stderr:\n%s\nstdout:\n%s", code, stderr, stdout)
	}

	// docs render ignores unreferenced consumer docs and preserves them.
	beforeData := readMainFile(t, filepath.Join(target, "docs/spec/data-model.md"))
	beforeADR := readMainFile(t, filepath.Join(target, "docs/adr/9999-custom.md"))
	_, stderr, code = runRootAt(t, nil, "docs", "render", "--force", "--json")
	if code != 0 {
		t.Fatalf("docs render exit = %d; stderr:\n%s", code, stderr)
	}
	projecttestMustFile(t, target, "docs/spec/data-model.md", beforeData)
	projecttestMustFile(t, target, "docs/adr/9999-custom.md", beforeADR)

	// A normal app new still succeeds with consumer docs present.
	_, stderr, code = runRootAt(t, &fakeToolRunner{writeArtifacts: true},
		"app", "new", "extra", "--service", "--grpc-port", "9006", "--image-prefix", "xianke")
	if code != 0 {
		t.Fatalf("app new with consumer docs exit = %d; stderr:\n%s", code, stderr)
	}
	if strings.Contains(readMainFile(t, filepath.Join(target, "docs/spec/data-model.md")), "kratos-kit") {
		t.Errorf("consumer custom doc was modified")
	}
}
