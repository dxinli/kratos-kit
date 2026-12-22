package new

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/dxinli/kratos-kit/internal/blueprint"
	"github.com/dxinli/kratos-kit/internal/preset"
)

type errorDetail struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// runError is the stable command error carrying a machine-readable code and
// optional field/step details. Plain errors are mapped to invalid_input when
// --json is active.
type runError struct {
	Code    string
	Message string
	Details []errorDetail
	Err     error
}

func (e *runError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Code
}

func (e *runError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type failureEnvelope struct {
	OK    bool        `json:"ok"`
	Error failureBody `json:"error"`
}

type failureBody struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Details []errorDetail `json:"details,omitempty"`
}

// writeFailureJSON writes the unified {"ok":false,"error":{...}} object.
func writeFailureJSON(w io.Writer, err error) error {
	re := commandRunError(err)
	return encodeJSON(w, failureEnvelope{
		OK: false,
		Error: failureBody{
			Code:    re.Code,
			Message: re.Message,
			Details: re.Details,
		},
	})
}

func commandRunError(err error) *runError {
	if re, ok := errors.AsType[*runError](err); ok {
		return re
	}
	_, isBlueprint := errors.AsType[*blueprint.Failure](err)
	_, isPreset := errors.AsType[*preset.Error](err)
	if isBlueprint || isPreset {
		if mapped, ok := mapBlueprintFailure(err).(*runError); ok {
			return mapped
		}
	}
	return &runError{Code: "invalid_input", Message: err.Error(), Err: err}
}

func encodeJSON(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	return nil
}

type projectOutput struct {
	Name   string `json:"name"`
	Layout string `json:"layout"`
	Preset string `json:"preset,omitempty"`
}

type resultOutput struct {
	OK        bool                  `json:"ok"`
	Dir       string                `json:"dir"`
	Name      string                `json:"name"`
	Module    string                `json:"module"`
	Project   projectOutput         `json:"project"`
	Preset    *blueprint.PresetInfo `json:"preset"`
	Blueprint string                `json:"blueprint"`
	Packs     []string              `json:"packs"`
	Steps     []blueprint.Step      `json:"steps"`
	Docs      []docsAction          `json:"docs"`
	Warnings  []string              `json:"warnings"`
}

func (o *orchestration) resultJSON() resultOutput {
	blueprintDisplay := ""
	if o.bp.present {
		blueprintDisplay = o.bp.display
	}
	warnings := o.warnings
	if warnings == nil {
		warnings = []string{}
	}
	docsPlan := o.docsPlan
	if docsPlan == nil {
		docsPlan = []docsAction{}
	}
	steps := o.steps
	if steps == nil {
		steps = []blueprint.Step{}
	}
	return resultOutput{
		OK:     true,
		Dir:    o.ctx.target,
		Name:   o.ctx.name,
		Module: o.ctx.targetIdentity.module,
		Project: projectOutput{
			Name:   o.project.Name,
			Layout: o.project.Layout,
			Preset: o.project.Preset,
		},
		Preset:    o.presetInfo,
		Blueprint: blueprintDisplay,
		Packs:     nonNilStrings(o.packs),
		Steps:     steps,
		Docs:      docsPlan,
		Warnings:  warnings,
	}
}

func (o *orchestration) printHuman(stdout, stderr io.Writer, dryRun bool) {
	for _, warning := range o.warnings {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", warning)
	}
	_, _ = fmt.Fprintf(stdout, "Project: %s\n", o.ctx.name)
	_, _ = fmt.Fprintf(stdout, "Target: %s\n", o.ctx.target)
	_, _ = fmt.Fprintf(stdout, "Module: %s\n", o.ctx.targetIdentity.module)
	_, _ = fmt.Fprintf(stdout, "Layout: %s\n", o.project.Layout)
	if o.presetInfo != nil {
		_, _ = fmt.Fprintf(stdout, "Preset: %s (%s)\n", o.presetInfo.Name, o.presetInfo.Source.Describe())
	} else {
		_, _ = fmt.Fprintln(stdout, "Preset: -")
	}
	if o.bp.present {
		_, _ = fmt.Fprintf(stdout, "Blueprint: %s\n", o.bp.display)
	} else {
		_, _ = fmt.Fprintln(stdout, "Blueprint: -")
	}
	if len(o.packs) > 0 {
		_, _ = fmt.Fprintf(stdout, "Packs: %s\n", strings.Join(o.packs, ", "))
	} else {
		_, _ = fmt.Fprintln(stdout, "Packs: -")
	}

	_, _ = fmt.Fprintln(stdout, "Steps:")
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tKIND\tSTATUS\tSUMMARY")
	for _, step := range o.steps {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", step.ID, step.Kind, step.Status, orchestrationStepSummary(step))
	}
	_ = tw.Flush()

	_, _ = fmt.Fprintln(stdout, "Docs:")
	dw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(dw, "ACTION\tPATH")
	for _, action := range o.docsPlan {
		_, _ = fmt.Fprintf(dw, "%s\t%s\n", action.Action, action.Path)
	}
	_ = dw.Flush()

	if dryRun {
		_, _ = fmt.Fprintln(stdout, "Dry run: no files were written.")
		return
	}
	_, _ = fmt.Fprintln(stdout, "Next steps:")
	_, _ = fmt.Fprintf(stdout, "  cd %s\n", o.ctx.target)
	if len(o.apps) > 0 {
		_, _ = fmt.Fprintln(stdout, "  kratos-kit app list --check")
	}
}

func orchestrationStepSummary(step blueprint.Step) string {
	components := "-"
	if len(step.Components) > 0 {
		components = strings.Join(step.Components, ", ")
	}
	switch step.Kind {
	case "skeleton":
		return "create project skeleton and metadata"
	case "app_new":
		return fmt.Sprintf("%s, port %d, components %s", step.Layer, step.Port, components)
	case "component_add":
		return fmt.Sprintf("components %s", components)
	case "docs_render":
		return fmt.Sprintf("%d managed files", len(step.Files))
	default:
		return ""
	}
}
