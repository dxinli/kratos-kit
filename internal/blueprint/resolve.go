package blueprint

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/gitsource"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
)

const blueprintFileName = "blueprint.toml"

// Validate parses, resolves and validates a blueprint without writing any
// files. On success the caller must Close the result.
func Validate(opts Options) (*Result, error) {
	return resolveBlueprint(opts)
}

func resolveBlueprint(opts Options) (*Result, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, &Failure{Path: blueprintFileName, Errors: []ValidationError{{
			Code:    "schema_invalid",
			Message: fmt.Sprintf("resolve working directory: %v", err),
		}}}
	}
	displayPath, absPath, failure := resolveBlueprintPath(opts.Path, cwd)
	if failure != nil {
		return nil, failure
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		code := "blueprint_not_found"
		if !os.IsNotExist(err) {
			code = "schema_invalid"
		}
		return nil, &Failure{Path: displayPath, Errors: []ValidationError{{
			Path:    "",
			Code:    code,
			Message: fmt.Sprintf("read blueprint %s: %v", displayPath, err),
		}}}
	}
	doc, parseErrors := parseDocument(data)
	if doc == nil {
		return nil, &Failure{Path: displayPath, Errors: sortErrors(parseErrors)}
	}
	allErrors := append([]ValidationError(nil), parseErrors...)
	presetResult, presetErrors := resolvePreset(doc, opts, cwd)
	allErrors = append(allErrors, presetErrors...)

	projectRoot := adrProjectRoot(opts, absPath, cwd)
	adrDir := resolveADRDir(opts.ADRDir, projectRoot, filepath.Dir(absPath), cwd)
	result, semErrors := validateDocument(doc, presetResult, opts.Catalog, adrDir)
	allErrors = append(allErrors, semErrors...)
	if len(allErrors) > 0 {
		if presetResult != nil {
			_ = presetResult.Close()
		}
		return nil, &Failure{Path: displayPath, Errors: sortErrors(allErrors)}
	}
	result.Path = displayPath
	result.absPath = absPath
	result.blueprintDir = filepath.Dir(absPath)
	result.projectRoot = projectRoot
	result.ADRDir = adrDir
	if result.Preset == nil {
		result.Preset = presetResult
	}
	return result, nil
}

func resolveBlueprintPath(explicit, cwd string) (display, abs string, failure *Failure) {
	if explicit != "" {
		absPath, err := filepath.Abs(explicit)
		if err != nil {
			return explicit, "", &Failure{Path: explicit, Errors: []ValidationError{{
				Code:    "blueprint_not_found",
				Message: fmt.Sprintf("resolve blueprint path %s: %v", explicit, err),
			}}}
		}
		display = filepath.ToSlash(explicit)
		if _, err := os.Stat(absPath); err != nil {
			return display, "", &Failure{Path: display, Errors: []ValidationError{{
				Code:    "blueprint_not_found",
				Message: fmt.Sprintf("blueprint file %s not found", display),
			}}}
		}
		return display, absPath, nil
	}
	cwdCandidate := filepath.Join(cwd, blueprintFileName)
	if _, err := os.Stat(cwdCandidate); err == nil {
		return blueprintFileName, cwdCandidate, nil
	}
	if root := findProjectRootUp(cwd); root != "" {
		rootCandidate := filepath.Join(root, blueprintFileName)
		if _, err := os.Stat(rootCandidate); err == nil {
			rel, err := filepath.Rel(cwd, rootCandidate)
			if err == nil {
				return filepath.ToSlash(rel), rootCandidate, nil
			}
			return filepath.ToSlash(rootCandidate), rootCandidate, nil
		}
	}
	return blueprintFileName, "", &Failure{Path: blueprintFileName, Errors: []ValidationError{{
		Code:    "blueprint_not_found",
		Message: fmt.Sprintf("blueprint file %s not found", blueprintFileName),
	}}}
}

// findProjectRootUp walks up from start for the nearest kratos-kit.toml.
func findProjectRootUp(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		info, err := os.Stat(filepath.Join(dir, meta.FileName))
		if err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func adrProjectRoot(opts Options, absBlueprintPath, cwd string) string {
	if opts.ProjectDir != "" {
		if abs, err := filepath.Abs(opts.ProjectDir); err == nil {
			return abs
		}
	}
	if root := findProjectRootUp(filepath.Dir(absBlueprintPath)); root != "" {
		return root
	}
	return findProjectRootUp(cwd)
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func resolveADRDir(explicit, projectRoot, blueprintDir, cwd string) string {
	if explicit != "" {
		if filepath.IsAbs(explicit) {
			return filepath.Clean(explicit)
		}
		return filepath.Clean(filepath.Join(cwd, explicit))
	}
	if projectRoot != "" {
		projectADRs := filepath.Join(projectRoot, "docs", "adr")
		if dirExists(projectADRs) {
			return projectADRs
		}
		localADRs := filepath.Join(blueprintDir, "docs", "adr")
		if dirExists(localADRs) {
			return localADRs
		}
		return projectADRs
	}
	return filepath.Join(blueprintDir, "docs", "adr")
}

type presetSpec struct {
	ref   string
	pin   string
	label string
}

func resolvePreset(doc *document, opts Options, _ string) (*preset.Result, []ValidationError) {
	p := &parser{}
	bpRef := doc.preset
	bpPin := doc.presetRef
	bpGit := bpRef != "" && gitsource.LooksLikeURL(bpRef)
	if doc.presetRefPresent && !bpGit {
		p.add("preset_ref", "invalid_preset", "preset_ref is only allowed when preset is a git URL")
	}
	cliRef := opts.Preset
	cliPin := opts.PresetRef
	if cliPin != "" {
		target := cliRef
		if target == "" {
			target = bpRef
		}
		if target == "" {
			p.add("preset_ref", "invalid_preset", "--preset-ref requires --preset or a git URL preset in the blueprint")
		} else if !gitsource.LooksLikeURL(target) {
			p.add("preset_ref", "invalid_preset", "--preset-ref is only valid for git URL presets; %q is not a git URL", target)
		}
	}

	var specs []presetSpec
	if bpRef != "" {
		pin := ""
		if bpGit {
			pin = bpPin
		}
		specs = append(specs, presetSpec{ref: bpRef, pin: pin, label: "blueprint"})
	}
	if cliRef != "" {
		pin := cliPin
		if !gitsource.LooksLikeURL(cliRef) {
			pin = ""
		}
		specs = append(specs, presetSpec{ref: cliRef, pin: pin, label: "command line"})
	} else if cliPin != "" && bpGit {
		if bpPin != "" && bpPin != cliPin {
			p.add("preset_ref", "invalid_preset", "--preset-ref %q conflicts with blueprint preset_ref %q", cliPin, bpPin)
		} else if len(specs) > 0 {
			specs[0].pin = cliPin
		}
	}
	if len(specs) == 0 {
		if !doc.presetTypeInvalid {
			p.add("preset", "schema_invalid", "preset is required; set preset in the blueprint or pass --preset")
		}
		return nil, p.errors
	}

	type presetKey struct{ ref, pin string }
	type resolvedSpec struct {
		spec   presetSpec
		result *preset.Result
	}
	seen := map[presetKey]*preset.Result{}
	var results []resolvedSpec
	var unique []*preset.Result
	for _, sp := range specs {
		key := presetKey{ref: sp.ref, pin: sp.pin}
		if existing, ok := seen[key]; ok {
			results = append(results, resolvedSpec{spec: sp, result: existing})
			continue
		}
		res, err := preset.Resolve(sp.ref, sp.pin, opts.Catalog)
		if err != nil {
			p.errors = append(p.errors, mapPresetError(err)...)
			continue
		}
		seen[key] = res
		unique = append(unique, res)
		results = append(results, resolvedSpec{spec: sp, result: res})
	}
	closeAll := func() {
		for _, res := range unique {
			_ = res.Close()
		}
	}
	var chosen *preset.Result
	var chosenSpec presetSpec
	for _, rs := range results {
		if rs.result == nil {
			continue
		}
		if chosen == nil {
			chosen = rs.result
			chosenSpec = rs.spec
			continue
		}
		if chosen == rs.result {
			continue
		}
		if !sameSource(chosen.Source, rs.result.Source) {
			p.add("preset", "invalid_preset", "preset %q (%s) resolves to %s, which conflicts with %s preset %q (%s)",
				rs.spec.ref, rs.spec.label, rs.result.Source.Describe(), chosenSpec.label, chosenSpec.ref, chosen.Source.Describe())
		}
	}
	if len(p.errors) > 0 {
		closeAll()
		return nil, p.errors
	}
	for _, res := range unique {
		if res != chosen {
			_ = res.Close()
		}
	}
	return chosen, nil
}

func sameSource(a, b preset.Source) bool {
	return a.Kind == b.Kind && a.Value == b.Value && a.Ref == b.Ref && a.Commit == b.Commit
}

func mapPresetError(err error) []ValidationError {
	var pe *preset.Error
	if !errors.As(err, &pe) {
		return []ValidationError{{Path: "preset", Code: "invalid_preset", Message: err.Error()}}
	}
	code := pe.Code
	if code == "" {
		code = "invalid_preset"
	}
	if len(pe.Details) == 0 {
		msg := pe.Message
		if msg == "" {
			msg = err.Error()
		}
		return []ValidationError{{Path: "preset", Code: code, Message: msg}}
	}
	out := make([]ValidationError, 0, len(pe.Details))
	for _, detail := range pe.Details {
		path := "preset"
		if detail.Path == "preset-ref" {
			path = "preset_ref"
		}
		msg := detail.Message
		if msg == "" {
			msg = pe.Message
		} else if pe.Message != "" && !strings.Contains(msg, pe.Message) {
			msg = pe.Message + ": " + msg
		}
		if msg == "" {
			msg = err.Error()
		}
		out = append(out, ValidationError{Path: path, Code: code, Message: msg})
	}
	return out
}

func sortErrors(errs []ValidationError) []ValidationError {
	out := slices.Clone(errs)
	slices.SortStableFunc(out, func(a, b ValidationError) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if c := strings.Compare(a.Code, b.Code); c != 0 {
			return c
		}
		return strings.Compare(a.Message, b.Message)
	})
	deduped := make([]ValidationError, 0, len(out))
	for _, e := range out {
		if len(deduped) > 0 && deduped[len(deduped)-1] == e {
			continue
		}
		deduped = append(deduped, e)
	}
	return deduped
}
