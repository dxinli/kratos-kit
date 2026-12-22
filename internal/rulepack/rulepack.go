// Package rulepack owns the capability rule pack vocabulary, their canonical
// order, their embedded content assets and the activation derivation shared by
// preset queries, blueprints and documentation rendering.
package rulepack

import (
	"embed"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Capability rule pack names in canonical output order.
const (
	ServiceData     = "service-data"
	Messaging       = "messaging"
	InterfaceClient = "interface-client"
	APIPolicies     = "api-policies"
)

// PackMeta describes one capability rule pack for routing and validation.
type PackMeta struct {
	Name   string
	Prefix string
	Task   string
}

var metas = []PackMeta{
	{ServiceData, "DATA-", "数据层、表、迁移、sqlc、事务、PG 集成测试"},
	{Messaging, "MQ-", "RocketMQ、outbox、事件与消费者"},
	{InterfaceClient, "IFACE-", "BFF、下游客户端、OpenAPI/TS 契约"},
	{APIPolicies, "POLICY-", "鉴权、幂等、分页、导出、上传、限流、开放接口、回调"},
}

var canonical = []string{ServiceData, Messaging, InterfaceClient, APIPolicies}

//go:embed packs/*.md
var packAssets embed.FS

// All returns the known capability rule packs in canonical order.
func All() []string { return slices.Clone(canonical) }

// AllMeta returns the pack metadata in canonical order.
func AllMeta() []PackMeta { return slices.Clone(metas) }

// Meta returns the metadata of one known capability rule pack.
func Meta(name string) (PackMeta, bool) {
	for _, meta := range metas {
		if meta.Name == name {
			return meta, true
		}
	}
	return PackMeta{}, false
}

// Known reports whether name is a known capability rule pack.
func Known(name string) bool { return slices.Contains(canonical, name) }

// Sort deduplicates names and returns them in canonical order. Unknown names
// are dropped; validation checks pack names before Sort is called.
func Sort(names []string) []string {
	present := make(map[string]struct{}, len(names))
	for _, name := range names {
		present[name] = struct{}{}
	}
	out := make([]string, 0, len(present))
	for _, name := range canonical {
		if _, ok := present[name]; ok {
			out = append(out, name)
		}
	}
	return out
}

// ComponentPacks resolves one component name to the capability rule packs its
// manifest declares.
type ComponentPacks func(name string) ([]string, error)

// DeriveFromComponents resolves each unique component through lookup and
// derives the active capability packs together with the app layers and explicit
// extra packs. It is the catalog-driven entry point shared by preset queries,
// blueprint validation and documentation rendering.
func DeriveFromComponents(components, layers, extraPacks []string, lookup ComponentPacks) ([]string, error) {
	seen := make(map[string]bool, len(components))
	componentPacks := make([]string, 0, len(components))
	for _, name := range components {
		if seen[name] {
			continue
		}
		seen[name] = true
		if lookup == nil {
			return nil, fmt.Errorf("component catalog is unavailable")
		}
		packs, err := lookup(name)
		if err != nil {
			return nil, err
		}
		componentPacks = append(componentPacks, packs...)
	}
	return Derive(componentPacks, layers, extraPacks)
}

// Derive returns the capability packs activated by the union of the given
// component contributions, app layers and explicit extra packs, deduplicated
// and ordered canonically. An unknown pack name is an error.
func Derive(componentPacks, layers, extraPacks []string) ([]string, error) {
	all := make([]string, 0, len(componentPacks)+len(extraPacks)+1)
	for _, pack := range componentPacks {
		if !Known(pack) {
			return nil, fmt.Errorf("unknown capability rule pack %q", pack)
		}
		all = append(all, pack)
	}
	for _, layer := range layers {
		if layer == "interface" {
			all = append(all, InterfaceClient)
		}
	}
	for _, pack := range extraPacks {
		if !Known(pack) {
			return nil, fmt.Errorf("unknown capability rule pack %q", pack)
		}
		all = append(all, pack)
	}
	return Sort(all), nil
}

// Read returns the raw embedded source of one capability rule pack.
func Read(name string) (string, error) {
	if !Known(name) {
		return "", fmt.Errorf("unknown capability rule pack %q", name)
	}
	data, err := packAssets.ReadFile("packs/" + name + ".md")
	if err != nil {
		return "", fmt.Errorf("read capability rule pack %q: %w", name, err)
	}
	return string(data), nil
}

var (
	policyTokenRE = regexp.MustCompile(`\{\{policy:"([a-z][a-z0-9-]*(?:\.[a-z][a-z0-9_]*)+)"\}\}`)
	leftoverRE    = regexp.MustCompile(`\{\{|\}\}`)
)

// Render substitutes the policy placeholders of one capability rule pack with
// the effective policy values. Every referenced key must exist; a missing key
// is a render error and never leaves a placeholder in the output.
func Render(name string, policies map[string]any) (string, error) {
	raw, err := Read(name)
	if err != nil {
		return "", err
	}
	return renderSource(name, raw, policies)
}

func renderSource(name, raw string, policies map[string]any) (string, error) {
	var missing []string
	missingSeen := map[string]bool{}
	out := policyTokenRE.ReplaceAllStringFunc(raw, func(token string) string {
		match := policyTokenRE.FindStringSubmatch(token)
		key := match[1]
		value, ok := policies[key]
		if !ok {
			if !missingSeen[key] {
				missingSeen[key] = true
				missing = append(missing, key)
			}
			return token
		}
		return formatPolicyValue(value)
	})
	if len(missing) > 0 {
		sort.Strings(missing)
		return "", fmt.Errorf("rule pack %q references undefined policy %s", name, strings.Join(missing, ", "))
	}
	if leftoverRE.MatchString(out) {
		return "", fmt.Errorf("rule pack %q contains an unsupported template placeholder", name)
	}
	return out, nil
}

func formatPolicyValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}
