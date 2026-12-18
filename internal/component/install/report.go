package install

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// report handles the read-only modes: --dry-run prints the plan of the run
// and --check verifies the installed state without writing. Both exit
// non-zero when the installed state disagrees with the plan or the metadata.
func (r *run) report(changes *changes, manifests []component.Manifest) error {
	if r.opts.DryRun {
		return r.printPlan(changes, manifests)
	}
	return r.check(changes, manifests)
}

// printPlan prints what the run would write: files, seams and dependency
// changes per component. Nothing is written and no tool runs.
func (r *run) printPlan(changes *changes, manifests []component.Manifest) error {
	out := r.opts.Stdout
	if out == nil {
		out = io.Discard
	}
	_, _ = fmt.Fprintf(out, "dry run for app %s (%s):\n", r.opts.App.Name, r.opts.App.Layer)
	for _, manifest := range manifests {
		_, _ = fmt.Fprintf(out, "\ncomponent %s\n", manifest.Name)
		for _, entry := range changes.entriesOf(manifest.Name) {
			switch entry.kind {
			case changeFile:
				status := "write"
				if !entry.Create {
					status = "overwrite"
				}
				_, _ = fmt.Fprintf(out, "  %s %s\n", status, entry.Target)
			case changeSeam:
				_, _ = fmt.Fprintf(out, "  seam %s -> %s\n", entry.SeamMarker, entry.Target)
				if err := printSeamDetails(out, manifest, entry); err != nil {
					return err
				}
			case changeDep:
				label := entry.Dep.Kind
				if entry.Dep.Kind == "go.mod" && entry.Dep.Directive == "tool" {
					label = "go.mod tool"
				}
				if entry.Dep.Added {
					_, _ = fmt.Fprintf(out, "  add %s %s\n", label, entry.Dep.Path)
				} else {
					_, _ = fmt.Fprintf(out, "  keep %s %s (existing %s)\n", label, entry.Dep.Path, entry.Dep.From)
				}
			}
		}
	}
	return nil
}

// check verifies the installed state without writing: every component the
// metadata records is complete, and no component files exist unregistered.
// It exits non-zero on any drift.
func (r *run) check(changes *changes, manifests []component.Manifest) error {
	out := r.opts.Stdout
	if out == nil {
		out = io.Discard
	}
	var drifts []string
	for _, manifest := range manifests {
		if !r.hasComponent(manifest.Name) {
			drifts = append(drifts, fmt.Sprintf("component %q is not installed", manifest.Name))
			if len(r.missingFiles(manifest)) < len(manifest.Files) {
				drifts = append(drifts, fmt.Sprintf("component files for %q exist but %s does not record it", manifest.Name, meta.FileName))
			}
			continue
		}
		if missing := r.missingFiles(manifest); len(missing) > 0 {
			drifts = append(drifts, fmt.Sprintf("component %q misses files: %s", manifest.Name, strings.Join(missing, ", ")))
		}
		for _, seam := range manifest.Seams {
			if !seam.AppliesTo(r.opts.App.Layer) {
				continue
			}
			fragment, err := r.seamFragment(manifest, seam)
			if err != nil || fragment == "" {
				continue
			}
			current, err := r.readTarget(seam.Target)
			if err != nil || !seamApplied(seam.Marker, current, fragment) {
				drifts = append(drifts, fmt.Sprintf("component %q seam %s is not applied in %s", manifest.Name, seam.Marker, seam.Target))
			}
		}
	}
	for _, entry := range changes.entries {
		if entry.kind == changeFile && entry.Create && r.hasComponent(entry.Component) {
			drifts = append(drifts, fmt.Sprintf("component %q file %s is missing though metadata records the component", entry.Component, entry.Target))
		}
		if entry.kind == changeDep && entry.Dep != nil && entry.Dep.Added {
			label := entry.Dep.Kind
			if entry.Dep.Kind == "go.mod" {
				label = "go.mod " + entry.Dep.Directive
			}
			drifts = append(drifts, fmt.Sprintf("component %q misses %s %s", entry.Component, label, entry.Dep.Path))
		}
	}
	// The checked-in conf.pb.go must match its proto: a hand-edited conf.proto
	// without regeneration is drift even when every component file is present.
	if stale, err := tool.StaleConf(r.toolRequest(), r.opts.Runner); err != nil {
		drifts = append(drifts, fmt.Sprintf("conf artifacts: %v", err))
	} else if stale {
		drifts = append(drifts, "internal/conf/conf.pb.go is stale; run app component add to regenerate it")
	}
	if len(drifts) > 0 {
		sort.Strings(drifts)
		_, _ = fmt.Fprintf(out, "check failed for app %s (%s):\n", r.opts.App.Name, r.opts.App.Layer)
		for _, drift := range drifts {
			_, _ = fmt.Fprintf(out, "  drift: %s\n", drift)
		}
		return fmt.Errorf("%d component drift(s) for app %q", len(drifts), r.opts.App.Name)
	}
	_, _ = fmt.Fprintf(out, "check passed for app %s (%s)\n", r.opts.App.Name, r.opts.App.Layer)
	return nil
}

// printSeamDetails expands the structured content of a planned seam below its
// line: proto fields added to shared config messages and the config keys a
// config-data fragment would write.
func printSeamDetails(out io.Writer, manifest component.Manifest, entry change) error {
	switch entry.SeamMarker {
	case "conf-fields", "bootstrap-fields":
		for _, field := range protoFieldsForSeam(manifest, entry.SeamMarker) {
			_, _ = fmt.Fprintf(out, "  proto field %s.%s = %s (number %d)\n", field.Message, field.Name, field.Type, field.Number)
		}
	case "bootstrap-data":
		_, _ = fmt.Fprintln(out, "  proto field Bootstrap.data = Data (number 2)")
	case "config-data":
		keys, err := configKeys(entry.Fragment)
		if err != nil {
			return fmt.Errorf("plan config keys of component %s: %w", manifest.Name, err)
		}
		for _, key := range keys {
			_, _ = fmt.Fprintf(out, "  config key %s\n", key)
		}
	}
	return nil
}

// protoFieldsForSeam selects the manifest proto fields a shared conf seam
// writes: conf-fields adds fields to Data, bootstrap-fields to Bootstrap.
func protoFieldsForSeam(manifest component.Manifest, marker string) []component.ProtoField {
	message := "Data"
	if marker == "bootstrap-fields" {
		message = "Bootstrap"
	}
	var fields []component.ProtoField
	for _, field := range manifest.ProtoFields {
		if field.Message == message {
			fields = append(fields, field)
		}
	}
	return fields
}

// configKeys lists the dotted config keys a config-data fragment writes,
// rooted at the fragment's config root (data by default). It reads the simple
// YAML key lines of the fragment; the fragment is kit-rendered, not free-form
// user YAML, so indentation-based key extraction is enough.
func configKeys(fragment string) ([]string, error) {
	root, err := configDataRootKey(fragment)
	if err != nil {
		return nil, err
	}
	type scope struct {
		indent int
		key    string
	}
	stack := []scope{{indent: -1, key: root}}
	var keys []string
	for _, line := range fragmentBodyLines(fragment) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		colon := strings.Index(trimmed, ":")
		if colon <= 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:colon])
		if key == "" || strings.ContainsAny(key, " \"'{}[]") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		for len(stack) > 1 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		parts := make([]string, 0, len(stack)+1)
		for _, item := range stack {
			parts = append(parts, item.key)
		}
		parts = append(parts, key)
		keys = append(keys, strings.Join(parts, "."))
		stack = append(stack, scope{indent: indent, key: key})
	}
	if len(keys) == 0 {
		keys = append(keys, root)
	}
	return keys, nil
}

// entriesOf returns the plan entries of one component.
func (c *changes) entriesOf(componentName string) []change {
	var entries []change
	for _, entry := range c.entries {
		if entry.Component == componentName {
			entries = append(entries, entry)
		}
	}
	return entries
}
