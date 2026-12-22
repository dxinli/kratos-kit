package rulepack_test

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/preset"
	"github.com/dxinli/kratos-kit/internal/rulepack"
)

var (
	ruleIDRE       = regexp.MustCompile(`(?m)^\s*[-*]\s+\*\*([A-Za-z][A-Za-z0-9]*(?:-[A-Za-z0-9]+)+)\*\*`)
	policyTokenRE  = regexp.MustCompile(`\{\{policy:"([a-z][a-z0-9-]*(?:\.[a-z][a-z0-9_]*)+)"\}\}`)
	placeholderRE  = regexp.MustCompile(`\{\{[^{}]*\}\}`)
	packTaskPrefix = map[string]string{
		rulepack.ServiceData:     "DATA-",
		rulepack.Messaging:       "MQ-",
		rulepack.InterfaceClient: "IFACE-",
		rulepack.APIPolicies:     "POLICY-",
	}
)

func TestDeriveDeduplicatesAndOrdersCanonically(t *testing.T) {
	got, err := rulepack.Derive(
		[]string{"messaging", "service-data", "service-data"},
		[]string{"service", "interface"},
		[]string{"api-policies", "interface-client"},
	)
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	want := []string{"service-data", "messaging", "interface-client", "api-policies"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Derive = %v, want %v", got, want)
	}
}

func TestDeriveRejectsUnknownPack(t *testing.T) {
	if _, err := rulepack.Derive([]string{"bogus"}, nil, nil); err == nil {
		t.Fatal("Derive accepted unknown component pack")
	}
	if _, err := rulepack.Derive(nil, nil, []string{"core"}); err == nil {
		t.Fatal("Derive accepted unknown extra pack")
	}
}

func TestPackAssetsCarryStablePrefixedUniqueRuleIDs(t *testing.T) {
	seen := map[string]string{}
	allMeta := rulepack.AllMeta()
	if len(allMeta) != len(rulepack.All()) {
		t.Fatalf("AllMeta count = %d, want %d", len(allMeta), len(rulepack.All()))
	}
	for _, meta := range allMeta {
		if meta.Name != rulepack.All()[slices.IndexFunc(rulepack.All(), func(n string) bool { return n == meta.Name })] {
			t.Errorf("AllMeta order diverges at %s", meta.Name)
		}
		raw, err := rulepack.Read(meta.Name)
		if err != nil {
			t.Fatalf("Read(%s): %v", meta.Name, err)
		}
		if len(raw) == 0 {
			t.Errorf("pack %s is empty", meta.Name)
		}
		if len(raw) > 8*1024 {
			t.Errorf("pack %s is %d bytes, want <= 8192", meta.Name, len(raw))
		}
		if meta.Task == "" {
			t.Errorf("pack %s has no routing task", meta.Name)
		}
		prefix := packTaskPrefix[meta.Name]
		ids := ruleIDRE.FindAllStringSubmatch(raw, -1)
		if len(ids) == 0 {
			t.Errorf("pack %s has no rule IDs", meta.Name)
		}
		for _, match := range ids {
			id := match[1]
			if !strings.HasPrefix(id, prefix) {
				t.Errorf("pack %s rule %q does not use prefix %s", meta.Name, id, prefix)
			}
			if prev, dup := seen[id]; dup {
				t.Errorf("rule %q duplicated in %s and %s", id, prev, meta.Name)
			}
			seen[id] = meta.Name
		}
		for _, forbidden := range []string{
			"若安装", "如果安装", "若 ", "尚未生成", "模板与 kratos-kit 的分工", "模板、应用骨架与组件的分工",
			"由 kratos-kit 发布版本", "preset.toml", "layout/", "kratos-kit:",
		} {
			if strings.Contains(raw, forbidden) {
				t.Errorf("pack %s contains forbidden text %q", meta.Name, forbidden)
			}
		}
		// All template placeholders must be valid policy tokens.
		for _, token := range placeholderRE.FindAllString(raw, -1) {
			if !policyTokenRE.MatchString(token) {
				t.Errorf("pack %s contains non-policy placeholder %q", meta.Name, token)
			}
		}
		if strings.Contains(policyTokenRE.ReplaceAllString(raw, ""), "{{") {
			t.Errorf("pack %s contains a malformed placeholder", meta.Name)
		}
	}
	if _, err := rulepack.Read("unknown"); err == nil {
		t.Fatal("Read accepted unknown pack")
	}
}

func TestPackPolicyPlaceholdersSubstituteAndFailWhenMissing(t *testing.T) {
	defaultPolicies := map[string]any{
		"api.page.default_size":    int64(20),
		"api.page.max_size":        int64(100),
		"api.export.sync_max_rows": int64(50000),
		"api.idempotency.ttl":      "24h",
		"api.batch.max_items":      int64(200),
		"api.upload.temp_ttl":      "24h",
	}
	raw, err := rulepack.Read(rulepack.APIPolicies)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	tokens := policyTokenRE.FindAllStringSubmatch(raw, -1)
	if len(tokens) == 0 {
		t.Fatal("api-policies pack has no policy placeholders")
	}
	seen := map[string]bool{}
	for _, match := range tokens {
		seen[match[1]] = true
		if _, ok := defaultPolicies[match[1]]; !ok {
			t.Errorf("api-policies references policy %q not provided by the default preset", match[1])
		}
	}
	for _, key := range []string{
		"api.page.default_size", "api.page.max_size", "api.export.sync_max_rows",
		"api.idempotency.ttl", "api.batch.max_items", "api.upload.temp_ttl",
	} {
		if !seen[key] {
			t.Errorf("api-policies pack does not reference policy %q", key)
		}
	}

	out, err := rulepack.Render(rulepack.APIPolicies, defaultPolicies)
	if err != nil {
		t.Fatalf("Render defaults: %v", err)
	}
	if strings.Contains(out, "{{") {
		t.Errorf("rendered pack still contains placeholders:\n%s", out)
	}
	for _, want := range []string{"20", "100", "50000", "24h", "200"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered default pack missing substituted value %q", want)
		}
	}

	overrides := map[string]any{}
	maps.Copy(overrides, defaultPolicies)
	overrides["api.page.default_size"] = 10
	overrides["api.batch.max_items"] = 50
	out, err = rulepack.Render(rulepack.APIPolicies, overrides)
	if err != nil {
		t.Fatalf("Render overrides: %v", err)
	}
	if strings.Contains(out, "{{") || !strings.Contains(out, "10") || !strings.Contains(out, "50") {
		t.Errorf("rendered override pack lacks override values:\n%s", out)
	}

	delete(overrides, "api.page.max_size")
	if out, err := rulepack.Render(rulepack.APIPolicies, overrides); err == nil {
		t.Fatal("Render succeeded with a missing policy key")
	} else if strings.Contains(out, "{{") {
		t.Errorf("failed render returned a placeholder: %q", out)
	} else if !strings.Contains(err.Error(), "api.page.max_size") {
		t.Errorf("missing policy error = %v, want key mentioned", err)
	}
}

func TestPackActivationHasNoOrphanPack(t *testing.T) {
	catalog := component.EmbeddedCatalog{}
	triggers := map[string]bool{}
	for _, name := range catalog.Components() {
		manifest, err := catalog.Manifest(name)
		if err != nil {
			t.Fatalf("manifest %s: %v", name, err)
		}
		for _, pack := range manifest.RulePacks {
			if !rulepack.Known(pack) {
				t.Errorf("component %s declares unknown pack %q", name, pack)
			}
			triggers[pack] = true
		}
	}
	triggers[rulepack.InterfaceClient] = true // any interface app layer activates it
	def, err := preset.Resolve("default", "", &catalog)
	if err != nil {
		t.Fatalf("resolve default preset: %v", err)
	}
	defer func() { _ = def.Close() }()
	for _, pack := range def.ExtraPacks {
		triggers[pack] = true
	}
	for _, pack := range rulepack.All() {
		if !triggers[pack] {
			t.Errorf("capability pack %q is an orphan with no component, layer or preset trigger", pack)
		}
	}
	if !triggers[rulepack.Messaging] {
		t.Error("messaging pack has no component trigger")
	}
}

func TestCoreRuleSourcesMeetBudgetsPrefixesAndCleanliness(t *testing.T) {
	root := filepath.Join("..", "..", "layout", "docs", "agents", "rules")
	budgets := map[string]int{
		"coding.md":      12 * 1024,
		"engineering.md": 8 * 1024,
		"adr.md":         4 * 1024,
	}
	prefixes := map[string][]string{
		"coding.md":      {"ARCH-", "API-def-", "API-err-", "API-ver-", "CFG-", "TEST-"},
		"engineering.md": {"MAKE-", "TOOL-", "CI-", "ENV-", "COLLAB-"},
		"adr.md":         {"ADR-"},
	}
	seen := map[string]string{}
	total := 0
	for file, budget := range budgets {
		data, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		total += len(data)
		if len(data) > budget {
			t.Errorf("%s is %d bytes, want <= %d", file, len(data), budget)
		}
		text := string(data)
		matches := ruleIDRE.FindAllStringSubmatch(text, -1)
		if len(matches) == 0 {
			t.Errorf("%s has no rule IDs", file)
		}
		for _, match := range matches {
			id := match[1]
			ok := false
			for _, prefix := range prefixes[file] {
				if strings.HasPrefix(id, prefix) {
					ok = true
					break
				}
			}
			if !ok {
				t.Errorf("%s has rule ID %q outside allowed core prefixes", file, id)
			}
			if prev, dup := seen[id]; dup {
				t.Errorf("rule %q duplicated in %s and %s", id, prev, file)
			}
			seen[id] = file
		}
		for _, forbidden := range []string{
			"若安装", "如果安装", "尚未生成", "模板与 kratos-kit 的分工", "模板、应用骨架与组件的分工",
			"由 kratos-kit 发布版本", "API-auth-", "API-idem-", "API-page-", "API-lim-", "API-open-", "API-cb-",
		} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s contains forbidden text %q", file, forbidden)
			}
		}
	}
	if total > 24*1024 {
		t.Errorf("core rules total %d bytes, want <= 24576", total)
	}
	coding, err := os.ReadFile(filepath.Join(root, "coding.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{
		"postgres", "PostgreSQL", "Redis", "redis", "RocketMQ", "rocketmq", "sqlc", "goose", "grpc-client", "outbox",
		"BFF", "OpenAPI", "clients/packages/types",
	} {
		if strings.Contains(string(coding), forbidden) {
			t.Errorf("core coding.md still contains capability-specific text %q", forbidden)
		}
	}
	for _, required := range []string{
		"ARCH-struct-01", "ARCH-dep-01", "ARCH-name-01", "ARCH-layer-01",
		"API-def-01", "API-err-01", "API-ver-01", "CFG-01", "TEST-01",
	} {
		if !strings.Contains(string(coding), required) {
			t.Errorf("core coding.md lacks %s", required)
		}
	}
}

func TestDeriveFromComponentsUsesLookupOncePerComponent(t *testing.T) {
	calls := map[string]int{}
	lookup := func(name string) ([]string, error) {
		calls[name]++
		switch name {
		case "a":
			return []string{"messaging", "service-data"}, nil
		case "b":
			return []string{"service-data"}, nil
		default:
			return nil, nil
		}
	}
	got, err := rulepack.DeriveFromComponents(
		[]string{"a", "a", "b"},
		[]string{"service", "interface"},
		[]string{"api-policies"},
		lookup,
	)
	if err != nil {
		t.Fatalf("DeriveFromComponents: %v", err)
	}
	want := []string{"service-data", "messaging", "interface-client", "api-policies"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("packs = %v, want %v", got, want)
	}
	if calls["a"] != 1 || calls["b"] != 1 {
		t.Errorf("lookup calls = %v, want once per unique component", calls)
	}
	if _, err := rulepack.DeriveFromComponents([]string{"bad"}, nil, nil, func(string) ([]string, error) {
		return nil, os.ErrNotExist
	}); err == nil {
		t.Fatal("lookup error was ignored")
	}
}
