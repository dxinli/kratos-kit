package install

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// changeKind classifies one planned change for the --dry-run report.
type changeKind int

const (
	changeFile changeKind = iota // a component-owned leaf file
	changeSeam                   // an assembly-seam fragment written into a target file
	changeDep                    // a go.mod / mise.toml entry added
)

// change is one planned write of the run.
type change struct {
	kind changeKind
	// Component is the component the change belongs to.
	Component string
	// Target is the app-relative path of the written file (for file and seam
	// changes) or the declared module / tool path (for dep changes).
	Target string
	// Create reports whether the target did not exist before this run.
	Create bool
	// Fragment is the seam text written into Target (seam changes only).
	Fragment string
	// SeamMarker is the kratos-kit marker the fragment is written at.
	SeamMarker string
	// Dep records a dependency / tool version change.
	Dep *depChange
}

// hasWork reports whether the plan contains an actual write: a file or seam
// to create/update, or a dependency entry to add. "keep" dependency notices
// are plan output, not work, so a complete component reinstall stays a no-op.
func (c *changes) hasWork() bool {
	for _, entry := range c.entries {
		switch entry.kind {
		case changeFile, changeSeam:
			return true
		case changeDep:
			if entry.Dep != nil && entry.Dep.Added {
				return true
			}
		}
	}
	return false
}

// depChange is one go.mod or mise.toml entry decision.
type depChange struct {
	// Kind is "go.mod" or "mise.toml".
	Kind string
	// Directive is "require", "tool" or "mise".
	Directive string
	// Path is the declared module path, tool package path or mise spec key.
	Path string
	// From is the version already recorded, or "" when the entry is new.
	From string
	// To is the version policy writes: the existing entry's version for
	// notices, or the component default for new entries.
	To string
	// Added reports whether the entry is new.
	Added bool
}

// changes is the whole rendered plan of one run.
type changes struct {
	entries []change
}

// addFile records one component-owned file write.
func (c *changes) addFile(componentName, dst string, create bool, content []byte) {
	c.entries = append(c.entries, change{
		kind:      changeFile,
		Component: componentName,
		Target:    dst,
		Create:    create,
		Fragment:  string(content),
	})
}

// addSeam records one seam fragment write.
func (c *changes) addSeam(componentName, target, marker, fragment string) {
	c.entries = append(c.entries, change{
		kind:       changeSeam,
		Component:  componentName,
		Target:     target,
		SeamMarker: marker,
		Fragment:   fragment,
	})
}

// addDep records one dependency / tool decision.
func (c *changes) addDep(componentName, kind, directive, path, from, to string, added bool) {
	c.entries = append(c.entries, change{
		kind:      changeDep,
		Component: componentName,
		Target:    path,
		Dep:       &depChange{Kind: kind, Directive: directive, Path: path, From: from, To: to, Added: added},
	})
}

// buildChanges renders every component and computes what each install state
// needs: which owned files and seams are missing, which go.mod entries the
// version policy writes. Rendering happens in memory; nothing reaches disk
// until apply snapshots and writes.
func (r *run) buildChanges(manifests []component.Manifest) (*changes, error) {
	ch := &changes{}
	for _, manifest := range manifests {
		if err := r.buildComponentChanges(manifest, ch); err != nil {
			return nil, err
		}
	}
	// Dependency policy runs once across all resolved manifests so a tool and
	// its module, or duplicate declarations from several components, share a
	// single planned require/tool entry.
	if err := r.depChanges(manifests, ch); err != nil {
		return nil, err
	}
	sort.SliceStable(ch.entries, func(i, j int) bool {
		if ch.entries[i].Component != ch.entries[j].Component {
			return ch.entries[i].Component < ch.entries[j].Component
		}
		return ch.entries[i].Target < ch.entries[j].Target
	})
	return ch, nil
}

// installedComponents returns the components recorded for the app.
func (r *run) installedComponents() []meta.Component {
	return r.opts.App.Components
}

// hasComponent reports whether the app's metadata records name.
func (r *run) hasComponent(name string) bool {
	for _, c := range r.installedComponents() {
		if c.Name == name {
			return true
		}
	}
	return false
}

// fileExists reports whether the app-relative dst exists, caching the result
// for the planning phase so shared targets are stat-ed once.
func (r *run) fileExists(dst string) bool {
	if exists, ok := r.fileExistsCache[dst]; ok {
		return exists
	}
	if r.fileExistsCache == nil {
		r.fileExistsCache = make(map[string]bool, 8)
	}
	_, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(filepath.Join(r.appDir, dst))))
	exists := err == nil
	r.fileExistsCache[dst] = exists
	return exists
}

// readTarget returns the current bytes of an app-relative target file.
func (r *run) readTarget(target string) (string, error) {
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(filepath.Join(r.appDir, target))))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", target, err)
	}
	return string(data), nil
}

// buildComponentChanges computes the changes one component needs under the
// four install states:
//  1. complete → no changes at all (idempotent reinstall);
//  2. recorded but partial → only missing files and seams;
//  3. unrecorded and absent → full install;
//  4. unrecorded but present → error unless --adopt, which registers and fills
//     seams only and never rewrites leaf files.
func (r *run) buildComponentChanges(manifest component.Manifest, ch *changes) error {
	registered := r.hasComponent(manifest.Name)
	files := r.missingFiles(manifest)
	if !registered && len(files) < len(manifest.Files) {
		if !r.opts.Adopt {
			return fmt.Errorf("component files for %q already exist under %s but %s does not record it; run `kratos-kit app component add %s %s --adopt` to register the existing install", manifest.Name, r.appDir, meta.FileName, r.opts.App.Name, manifest.Name)
		}
	}

	fsys, err := r.opts.Catalog.Open(manifest.Name)
	if err != nil {
		return err
	}

	// Owned leaf files: state 3 writes every file, state 2 writes only the
	// missing ones, state 4 (adopt) writes none.
	if !r.opts.Adopt {
		for _, file := range manifest.Files {
			exists := r.fileExists(file.Dst)
			if registered && exists {
				continue
			}
			content, err := r.renderComponentFile(fsys, manifest.Name, file.Src)
			if err != nil {
				return err
			}
			ch.addFile(manifest.Name, file.Dst, !exists, []byte(content))
		}
	}

	// Component conf proto plus the shared conf.proto imports and fields.
	if err := r.confChanges(manifest, ch); err != nil {
		return err
	}

	// Assembly seams: write only the fragments not already applied.
	for _, seam := range manifest.Seams {
		if !seam.AppliesTo(r.opts.App.Layer) {
			continue
		}
		if seam.Marker == "conf-imports" || seam.Marker == "conf-fields" || seam.Marker == "bootstrap-fields" {
			continue
		}
		fragment, err := r.renderSeam(manifest, seam)
		if err != nil {
			return err
		}
		if err := r.applySeam(manifest, seam, fragment, ch); err != nil {
			return err
		}
	}

	return nil
}
