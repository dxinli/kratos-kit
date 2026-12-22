package install

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// MissingSeams reports the seam targets whose fragment is not applied for one
// recorded component. It renders the same fragments the installer writes, so
// drift detection follows component templates instead of only checking that
// the shared marker line still exists. The check is read-only.
func MissingSeams(root string, app meta.App, manifest component.Manifest, catalog component.Catalog) ([]string, error) {
	r, err := newRun(Options{ProjectRoot: root, App: app, Catalog: catalog})
	if err != nil {
		return nil, err
	}
	type targetContent struct {
		content string
		err     error
	}
	targets := map[string]targetContent{}
	var missing []string
	for _, seam := range manifest.Seams {
		if !seam.AppliesTo(app.Layer) {
			continue
		}
		target := filepath.ToSlash(filepath.Join(r.appDir, seam.Target))
		loaded, ok := targets[seam.Target]
		if !ok {
			loaded.content, loaded.err = r.readTarget(seam.Target)
			targets[seam.Target] = loaded
		}
		if loaded.err != nil {
			missing = append(missing, target)
			continue
		}
		current := loaded.content
		marker := "kratos-kit:" + seam.Marker
		if !strings.Contains(current, marker) {
			missing = append(missing, target+" ("+marker+")")
			continue
		}
		fragment, err := r.seamFragment(manifest, seam)
		if err != nil {
			return nil, fmt.Errorf("render seam %s of component %q: %w", seam.Marker, manifest.Name, err)
		}
		if fragment == "" {
			continue
		}
		if !seamApplied(seam.Marker, current, fragment) {
			missing = append(missing, target+" ("+marker+")")
		}
	}
	return missing, nil
}
