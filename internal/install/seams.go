package install

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
)

// missingFiles lists the component-owned leaf files the app directory lacks.
func (r *run) missingFiles(manifest component.Manifest) []string {
	var missing []string
	for _, file := range manifest.Files {
		if !r.fileExists(file.Dst) {
			missing = append(missing, file.Dst)
		}
	}
	sort.Strings(missing)
	return missing
}

// seamsComplete reports whether every seam fragment of the component is
// already applied in its target file.
func (r *run) seamsComplete(manifest component.Manifest) bool {
	for _, seam := range manifest.Seams {
		fragment, err := r.seamFragment(manifest, seam)
		if err != nil || fragment == "" {
			continue
		}
		current, err := r.readTarget(seam.Target)
		if err != nil {
			return false
		}
		if !seamApplied(seam.Marker, current, fragment) {
			return false
		}
	}
	return true
}

// renderComponentFile renders one component template (a leaf file or a seam
// fragment) with the run data.
func (r *run) renderComponentFile(fsys fs.FS, componentName, src string) (string, error) {
	r.data.Component = componentName
	raw, err := fs.ReadFile(fsys, src)
	if err != nil {
		return "", fmt.Errorf("read template %s of component %s: %w", src, componentName, err)
	}
	return renderTemplate(src, string(raw), r.data)
}

// containsImport reports whether an import block region holds path.
func containsImport(region []string, path string) bool {
	for _, line := range region {
		if strings.Contains(line, `"`+path+`"`) {
			return true
		}
	}
	return false
}

// mergeImports adds the fragment-declared imports to a Go target's import
// block: an existing block gains the paths, a single import line becomes a
// block, and a target without imports gains one at the top.
func mergeImports(lines []string, imports map[string]bool) []string {
	var out []string
	block := -1
	wrote := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "import (":
			block = len(out)
			out = append(out, line)
		case block >= 0 && trimmed == ")":
			for _, path := range sortedKeys(imports) {
				if !containsImport(out[block+1:], path) {
					out = append(out, "\t\""+path+"\"")
				}
			}
			out = append(out, line)
			wrote = true
			block = -1
		case block >= 0:
			out = append(out, line)
		default:
			out = append(out, line)
		}
	}
	if len(imports) > 0 && !wrote {
		// No import block: promote a single import line or prepend one.
		for i, line := range out {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "import "); ok && !strings.HasPrefix(rest, "(") {
				path := strings.Trim(rest, `"`)
				var b strings.Builder
				b.WriteString("import (")
				b.WriteString("\n\t\"" + path + "\"")
				for _, p := range sortedKeys(imports) {
					if p != path {
						b.WriteString("\n\t\"" + p + "\"")
					}
				}
				b.WriteString("\n)")
				out = append(out[:i], append([]string{b.String()}, out[i+1:]...)...)
				wrote = true
				break
			}
		}
		if !wrote {
			var b strings.Builder
			b.WriteString("import (")
			for _, path := range sortedKeys(imports) {
				b.WriteString("\n\t\"" + path + "\"")
			}
			b.WriteString("\n)")
			out = append([]string{b.String()}, out...)
		}
	}
	return out
}

// seamFragment renders one seam fragment: component seam fragments come from
// the component template, shared conf.proto fragments are engine-built so the
// import path follows the project's buf module root.
func (r *run) seamFragment(manifest component.Manifest, seam component.Seam) (string, error) {
	switch seam.Marker {
	case "conf-imports", "conf-fields":
		return r.confFragment(manifest, seam)
	}
	return r.renderSeam(manifest, seam)
}

// renderSeam renders one component seam fragment; an empty fragment means the
// seam carries no changes (for example a ProviderSet the component does not
// grow).
func (r *run) renderSeam(manifest component.Manifest, seam component.Seam) (string, error) {
	r.data.Component = manifest.Name
	raw, err := readSeamTemplate(r.opts.Catalog, manifest.Name, seam.Template)
	if err != nil {
		return "", err
	}
	return renderTemplate(seam.Template, string(raw), r.data)
}

// readSeamTemplate reads one seam fragment template through the catalog.
func readSeamTemplate(catalog component.Catalog, componentName, template string) ([]byte, error) {
	fsys, err := catalog.Open(componentName)
	if err != nil {
		return nil, err
	}
	return fs.ReadFile(fsys, template)
}

// applySeam decides whether one seam fragment still needs writing: the
// fragment is skipped when it is already present in the target file, so
// repeated installs never duplicate a fragment or overwrite a hand edit.
func (r *run) applySeam(manifest component.Manifest, seam component.Seam, fragment string, ch *changes) error {
	if fragment == "" {
		return nil
	}
	current, err := r.readTarget(seam.Target)
	if err != nil {
		if os.IsNotExist(err) {
			// A seam target the component declares but the app lacks (for
			// example config.yaml before the first data component) is a
			// generation bug, not an adopt case: fail loudly.
			return fmt.Errorf("seam target %s of component %q does not exist", seam.Target, manifest.Name)
		}
		return err
	}
	if seamApplied(seam.Marker, current, fragment) {
		return nil
	}
	ch.addSeam(manifest.Name, seam.Target, seam.Marker, fragment)
	return nil
}

// seamApplied reports whether a seam fragment is already in its target.
// Import directives are writer instructions, not fragment text. Replacement
// seams (a struct, a signature, a method) match on their first lines because
// later seams insert inside the unit they replace; insertion seams match on
// the whole fragment.
func seamApplied(marker, current, fragment string) bool {
	// A config-data fragment whose body is only directives creates the root
	// key on a marker-less config.yaml; matching on the empty body would
	// always succeed, so an applied config-data seam is recognized by its
	// marker line instead.
	if marker == "config-data" {
		return strings.Contains(current, "kratos-kit:config-data")
	}
	body := withoutImportDirectives(fragment)
	if isReplacementSeam(marker) {
		lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
		if len(lines) == 0 {
			return false
		}
		if !strings.Contains(current, lines[0]) {
			return false
		}
		if len(lines) > 1 && !strings.Contains(current, lines[1]) {
			return false
		}
		return true
	}
	return strings.Contains(current, body)
}

// withoutImportDirectives drops the kratos-kit:import and
// kratos-kit:config-data-root directive lines from a fragment: directives are
// writer instructions, not fragment text, so an applied fragment's text must
// match what the writer actually wrote.
func withoutImportDirectives(fragment string) string {
	var lines []string
	for _, line := range strings.Split(fragment, "\n") {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "// "))
		if strings.HasPrefix(trimmed, "kratos-kit:import ") || strings.HasPrefix(trimmed, "kratos-kit:config-data-root ") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// isReplacementSeam reports whether the marker's fragment replaces a whole
// declaration unit instead of inserting lines after the marker.
func isReplacementSeam(marker string) bool {
	switch marker {
	case "data-fields", "data-params", "providers", "wire-params", "data-close":
		return true
	}
	return false
}

// confChanges renders the component conf proto and the shared conf.proto
// import and field seams for one component.
func (r *run) confChanges(manifest component.Manifest, ch *changes) error {
	// Component-owned conf_<component>.proto: kit generates the header, the
	// component template carries only the message body.
	fsys, err := r.opts.Catalog.Open(manifest.Name)
	if err != nil {
		return err
	}
	for _, protoFile := range manifest.ProtoFiles {
		if r.hasComponent(manifest.Name) && r.fileExists(protoFile.Dst) {
			continue
		}
		// A pre-component (v1) project inlines the message in the shared
		// conf.proto and has no conf seams to fill: adopt registers the
		// existing install and leaves the proto layout alone.
		if r.opts.Adopt && !r.sharedConfHasSeams() {
			continue
		}
		body, err := r.renderComponentFile(fsys, manifest.Name, protoFile.Src)
		if err != nil {
			return err
		}
		header, err := r.confProtoHeader()
		if err != nil {
			return err
		}
		ch.addFile(manifest.Name, protoFile.Dst, !r.fileExists(protoFile.Dst), []byte(header+"\n"+body))
	}

	for _, seam := range manifest.Seams {
		var fragment string
		switch seam.Marker {
		case "conf-imports":
			fragment, err = r.protoImportLine(manifest.Name)
			if err != nil {
				return err
			}
		case "conf-fields", "bootstrap-fields":
			for _, field := range manifest.ProtoFields {
				fragment, err = r.protoFieldLine(manifest, field)
				if err != nil {
					return err
				}
			}
		default:
			continue
		}
		if err := r.applySeam(manifest, seam, fragment, ch); err != nil {
			return err
		}
	}
	return nil
}

// sharedConfHasSeams reports whether the shared conf.proto carries the
// kratos-kit:conf-imports marker, i.e. whether this is a component-model app
// rather than a pre-component (v1) one.
func (r *run) sharedConfHasSeams() bool {
	return strings.Contains(r.current("internal/conf/conf.proto"), "kratos-kit:conf-imports")
}

// confFragment renders the shared conf.proto fragment one conf seam needs:
// the import line for conf-imports, the field line for conf-fields and
// bootstrap-fields (a Bootstrap message field, e.g. Clients).
func (r *run) confFragment(manifest component.Manifest, seam component.Seam) (string, error) {
	switch seam.Marker {
	case "conf-imports":
		return r.protoImportLine(manifest.Name)
	case "conf-fields", "bootstrap-fields":
		for _, field := range manifest.ProtoFields {
			if fragment, err := r.protoFieldLine(manifest, field); err != nil {
				return "", err
			} else if fragment != "" {
				return fragment, nil
			}
		}
	}
	return "", nil
}

// confProtoHeader generates the kit-owned header of one component conf proto
// matching the shared conf.proto's syntax, package and go_package.
func (r *run) confProtoHeader() (string, error) {
	shared, err := r.readTarget("internal/conf/conf.proto")
	if err != nil {
		return "", fmt.Errorf("read shared conf.proto: %w", err)
	}
	packageName, err := protoPackage(shared)
	if err != nil {
		return "", err
	}
	goPackage, err := protoGoPackage(shared)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("syntax = \"proto3\";\n\npackage %s;\n\nimport \"buf/validate/validate.proto\";\n\noption go_package = \"%s\";\n", packageName, goPackage), nil
}

// protoPackage extracts the package declaration of a proto file.
func protoPackage(content string) (string, error) {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package ") {
			return strings.Trim(strings.TrimPrefix(line, "package "), ";"), nil
		}
	}
	return "", fmt.Errorf("proto file has no package declaration")
}

// protoGoPackage extracts the go_package option of a proto file.
func protoGoPackage(content string) (string, error) {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "option go_package = "); ok {
			quoted := strings.TrimSuffix(strings.Trim(rest, `"`), `";`)
			if quoted == rest {
				return "", fmt.Errorf("proto go_package %q is not a quoted string", rest)
			}
			return quoted, nil
		}
	}
	return "", fmt.Errorf("proto file has no go_package option")
}

// protoFieldLine renders one shared-message field line from the manifest.
func (r *run) protoFieldLine(manifest component.Manifest, field component.ProtoField) (string, error) {
	line := fmt.Sprintf("  %s %s = %d [(buf.validate.field).required = true];", field.Type, field.Name, field.Number)
	if field.Number == 0 {
		return "", fmt.Errorf("component %q proto field %q has no number", manifest.Name, field.Name)
	}
	return line, nil
}

// protoImportLine renders the import of the component conf proto into the
// shared conf.proto. Buf resolves imports relative to the buf module root, so
// the module prefix of the app directory (buf.yaml `modules: - path:`,
// usually "app") is stripped.
func (r *run) protoImportLine(componentName string) (string, error) {
	relative := strings.TrimPrefix(r.appDir, bufModulePrefix(r.root))
	return fmt.Sprintf("import \"%s\";", filepath.ToSlash(filepath.Join(relative, "internal", "conf", componentProtoName(componentName)))), nil
}

// bufModulePrefix returns the modules.path prefix of the app directory from
// the project buf.yaml, or "" when buf.yaml declares no matching module.
func bufModulePrefix(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "buf.yaml"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "- path:"); ok {
			path := strings.TrimSpace(rest)
			if path == "app" {
				return "app/"
			}
		}
	}
	return ""
}

// componentProtoName returns the conf_<component>.proto file name of a
// component, with the component name's dashes in the file name replaced by
// underscores so the proto import always resolves.
func componentProtoName(componentName string) string {
	return "conf_" + strings.ReplaceAll(componentName, "-", "_") + ".proto"
}
