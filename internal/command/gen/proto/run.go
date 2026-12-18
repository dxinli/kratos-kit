package proto

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/apppath"
	"github.com/dxinli/kratos-kit/internal/crudproto"
	"github.com/dxinli/kratos-kit/internal/meta"
	protoscan "github.com/dxinli/kratos-kit/internal/proto"
	bizrepo "github.com/dxinli/kratos-kit/internal/repo"
	"github.com/dxinli/kratos-kit/internal/rewrite"
	"github.com/dxinli/kratos-kit/internal/snapshot"
)

// Options carries one gen proto run.
type Options struct {
	ProjectRoot string
	App         meta.App
	Module      string
	Stdout      io.Writer
	Stderr      io.Writer

	All    bool
	Repos  []string
	DryRun bool
	Check  bool
}

// change is one planned proto write.
type change struct {
	path    string
	content string
	kind    string
}

// Run executes one gen proto pass: it reads biz/repo.go, finds the Repos
// without a corresponding proto service, and writes the missing standard
// CRUD protos. It runs no tools; gen api compiles the contract.
func Run(opts Options) error {
	paths := apppath.NewAppPaths(apppath.Layer(opts.App.Layer), opts.App.Name)
	if paths.IsInterface() {
		if opts.Check {
			_, _ = fmt.Fprintf(opts.Stdout, "gen proto %s: interface app; protos are hand-written (nothing to check)\n", opts.App.Name)
			return nil
		}
		return fmt.Errorf("gen proto %s: interface apps hand-write their protos; CRUD proto generation applies to service/admin apps", opts.App.Name)
	}

	repos, err := loadRepos(opts, paths)
	if err != nil {
		return err
	}
	selected, err := selectRepos(repos, opts)
	if err != nil {
		return err
	}
	existing, err := protoscan.ServiceNames(filepath.Join(opts.ProjectRoot, filepath.FromSlash(paths.APIPath())))
	if err != nil {
		return err
	}
	changes, err := planChanges(opts, selected, existing)
	if err != nil {
		return err
	}
	if len(changes) == 0 && !opts.Check {
		_, _ = fmt.Fprintf(opts.Stdout, "gen proto %s: nothing to generate (proto layer already installed)\n", opts.App.Name)
		return nil
	}
	if opts.DryRun || opts.Check {
		return report(opts, changes)
	}
	return apply(opts, paths, changes)
}

// loadRepos parses biz/repo.go. gen data owns the file; gen proto only reads
// it.
func loadRepos(opts Options, paths apppath.AppPaths) ([]bizrepo.Interface, error) {
	repoPath := filepath.ToSlash(filepath.Join(paths.AppDir(), "internal", "biz", "repo.go"))
	data, err := os.ReadFile(filepath.Join(opts.ProjectRoot, filepath.FromSlash(repoPath)))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%s is missing; gen data populates biz/repo.go first", repoPath)
		}
		return nil, fmt.Errorf("read %s: %w", repoPath, err)
	}
	repos, err := bizrepo.Scan(string(data))
	if err != nil {
		return nil, err
	}
	if len(repos) == 0 {
		return nil, fmt.Errorf("%s declares no Repo interface; gen data populates biz/repo.go first", repoPath)
	}
	return repos, nil
}

// selectRepos resolves --all or --repo against the parsed Repos. The result is
// sorted by Repo name so plans and output are deterministic.
func selectRepos(repos []bizrepo.Interface, opts Options) ([]bizrepo.Interface, error) {
	if opts.All {
		selected := append([]bizrepo.Interface(nil), repos...)
		sort.Slice(selected, func(i, j int) bool { return selected[i].Name < selected[j].Name })
		return selected, nil
	}

	byName := map[string]bizrepo.Interface{}
	for _, repo := range repos {
		byName[repo.Name] = repo
	}
	seen := map[string]bool{}
	var selected []bizrepo.Interface
	for _, raw := range opts.Repos {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		repo, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("repo %q not found in biz/repo.go; available: %s", name, strings.Join(repoNames(repos), ", "))
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		if repo.Entity == "" || repo.EntityFields == nil {
			return nil, fmt.Errorf("repo %s has no entity struct in biz/repo.go; hand-write its proto", name)
		}
		selected = append(selected, repo)
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("gen proto needs --all or --repo <Name>")
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].Name < selected[j].Name })
	return selected, nil
}

// repoNames lists the parsed Repo names for error messages.
func repoNames(repos []bizrepo.Interface) []string {
	names := make([]string, 0, len(repos))
	for _, repo := range repos {
		names = append(names, repo.Name)
	}
	sort.Strings(names)
	return names
}

// planChanges derives one proto write per Repo without a corresponding proto
// service. An existing file at the target path is a refusal, never an
// overwrite: generated protos are create-only.
func planChanges(opts Options, repos []bizrepo.Interface, existing map[string]bool) ([]change, error) {
	var changes []change
	planned := map[string]bool{}
	for _, repo := range repos {
		if repo.Entity == "" || repo.EntityFields == nil {
			continue // --all skips hand-written Repos without an entity struct
		}
		service := crudproto.ServiceName(repo.Entity)
		if existing[service] {
			continue
		}
		path := crudproto.FileOf(opts.App.Name, repo.Entity)
		if planned[path] {
			continue
		}
		if rewrite.FileExists(opts.ProjectRoot, path) {
			return nil, fmt.Errorf("%s exists but does not declare service %s; hand-write the proto or remove the file so gen proto can create it", path, service)
		}
		content, err := crudproto.Render(opts.App.Name, opts.Module, repo)
		if err != nil {
			return nil, err
		}
		changes = append(changes, change{path: path, content: content, kind: "crud proto"})
		planned[path] = true
	}
	return changes, nil
}

// report prints the dry-run plan or verifies the installed proto layer.
func report(opts Options, changes []change) error {
	if opts.Check {
		drifted := false
		for _, c := range changes {
			if !rewrite.FileExists(opts.ProjectRoot, c.path) {
				_, _ = fmt.Fprintf(opts.Stdout, "drift: %s is missing\n", c.path)
				drifted = true
			}
		}
		if drifted {
			return fmt.Errorf("gen proto %s: drift detected; run gen proto to regenerate", opts.App.Name)
		}
		_, _ = fmt.Fprintf(opts.Stdout, "gen proto %s: proto layer passed\n", opts.App.Name)
		return nil
	}
	_, _ = fmt.Fprintf(opts.Stdout, "gen proto %s: plan:\n", opts.App.Name)
	for _, c := range changes {
		_, _ = fmt.Fprintf(opts.Stdout, "  %s: %s\n", c.kind, c.path)
	}
	return nil
}

// apply writes the planned protos. Any failure restores the pre-run proto
// directory; no tool runs, so the source files are the whole rollback scope.
func apply(opts Options, paths apppath.AppPaths, changes []change) error {
	pre := snapshot.Take(opts.ProjectRoot, []string{paths.APIPath()}, nil)
	fail := func(err error) error {
		if restoreErr := pre.Restore(); restoreErr != nil && opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "rollback: %v\n", restoreErr)
		}
		return err
	}
	for _, c := range changes {
		path := filepath.Join(opts.ProjectRoot, filepath.FromSlash(c.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fail(fmt.Errorf("create directory for %s: %w", c.path, err))
		}
		if err := os.WriteFile(path, []byte(c.content), 0o644); err != nil {
			return fail(fmt.Errorf("write %s: %w", c.path, err))
		}
	}
	_, _ = fmt.Fprintf(opts.Stdout, "gen proto %s: generated %d proto(s)\n", opts.App.Name, len(changes))
	for _, c := range changes {
		_, _ = fmt.Fprintf(opts.Stdout, "  %s: %s\n", c.kind, c.path)
	}
	return nil
}
