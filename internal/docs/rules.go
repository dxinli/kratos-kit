package docs

import (
	"regexp"
	"slices"
	"strings"
)

var (
	slotMarkerRE   = regexp.MustCompile(`<!--\s*kratos-kit:.*?-->`)
	headingRE      = regexp.MustCompile(`^(#{1,6})\s+`)
	ruleBulletRE   = regexp.MustCompile(`^\s*[-*]\s+\*\*([A-Za-z][A-Za-z0-9]*(?:-[A-Za-z0-9]+)+)\*\*`)
	pgWordRE       = regexp.MustCompile(`\bPG\b`)
	postgresWordRE = regexp.MustCompile(`(?i)\bpostgres(?:ql)?\b|\bpgx\b`)
	redisWordRE    = regexp.MustCompile(`(?i)\bredis\b`)
	rocketWordRE   = regexp.MustCompile(`(?i)\brocketmq\b`)
	componentRE    = map[string]*regexp.Regexp{
		"sqlc":        regexp.MustCompile(`\bsqlc\b`),
		"grpc-client": regexp.MustCompile(`\bgrpc-client\b`),
		"goose":       regexp.MustCompile(`\bgoose\b`),
		"outbox":      regexp.MustCompile(`\boutbox\b`),
	}
)

// producerProse lists layout production-perspective phrases that must never
// reach generated consumer documents.
var producerProse = []string{
	"模板与 kratos-kit 的分工",
	"尚未生成的部分",
	"由 kratos-kit 发布版本",
	"模板、应用骨架与组件的分工",
}

// sanitizeSource normalizes line endings and removes template slot markers and
// producer-only prose from a layout documentation source.
func sanitizeSource(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = slotMarkerRE.ReplaceAllString(value, "")
	lines := strings.Split(value, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if hasProducerProse(line) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func hasProducerProse(line string) bool {
	return slices.ContainsFunc(producerProse, func(phrase string) bool {
		return strings.Contains(line, phrase)
	})
}

type markdownNode struct {
	level    int
	heading  string
	body     []string
	children []*markdownNode
}

// filterRuleDoc keeps only the core rule groups for kind and strips rules
// whose wording depends on a component that is not installed in the project.
// It also removes sections that would be left with no rules. This transform
// keeps finished core rules free of pack-only content until #74 splits the
// layout rule sources and introduces capability packs.
func filterRuleDoc(kind, raw string, installed map[string]bool) string {
	sanitized := sanitizeSource(raw)
	lines := strings.Split(sanitized, "\n")
	root := &markdownNode{level: 0}
	stack := []*markdownNode{root}
	for _, line := range lines {
		if match := headingRE.FindStringSubmatch(line); match != nil {
			level := len(match[1])
			for len(stack) > 1 && stack[len(stack)-1].level >= level {
				stack = stack[:len(stack)-1]
			}
			node := &markdownNode{level: level, heading: line}
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, node)
			stack = append(stack, node)
			continue
		}
		cur := stack[len(stack)-1]
		cur.body = append(cur.body, line)
	}

	type keepInfo struct {
		keep    bool
		hasKept bool
	}
	var decide func(node *markdownNode) keepInfo
	decide = func(node *markdownNode) keepInfo {
		anyRule := false
		hasKept := false
		keptBody := make([]string, 0, len(node.body))
		for _, line := range node.body {
			if id := ruleID(line); id != "" {
				anyRule = true
				if coreRuleAllowed(kind, id) && ruleComponentsInstalled(line, installed) {
					hasKept = true
					keptBody = append(keptBody, line)
				}
				continue
			}
			keptBody = append(keptBody, line)
		}
		anyChildRule := false
		childKept := make([]*markdownNode, 0, len(node.children))
		for _, child := range node.children {
			childAnyRule := subtreeHasRule(child)
			info := decide(child)
			if childAnyRule {
				anyChildRule = true
			}
			if info.hasKept {
				hasKept = true
			}
			if info.keep {
				childKept = append(childKept, child)
			}
		}
		subtreeAnyRule := anyRule || anyChildRule
		if subtreeAnyRule && !hasKept {
			return keepInfo{keep: false, hasKept: false}
		}
		node.body = keptBody
		node.children = childKept
		return keepInfo{keep: true, hasKept: hasKept}
	}
	decide(root)

	var out []string
	var emit func(node *markdownNode)
	emit = func(node *markdownNode) {
		if node.heading != "" {
			out = append(out, node.heading)
		}
		out = append(out, node.body...)
		for _, child := range node.children {
			emit(child)
		}
	}
	emit(root)
	return collapseBlankLines(strings.Join(out, "\n"))
}

func subtreeHasRule(node *markdownNode) bool {
	if slices.ContainsFunc(node.body, func(line string) bool { return ruleID(line) != "" }) {
		return true
	}
	return slices.ContainsFunc(node.children, subtreeHasRule)
}

func ruleID(line string) string {
	match := ruleBulletRE.FindStringSubmatch(line)
	if match == nil {
		return ""
	}
	return match[1]
}

func coreRuleAllowed(kind, id string) bool {
	switch kind {
	case "coding":
		return strings.HasPrefix(id, "ARCH-") ||
			strings.HasPrefix(id, "API-def-") ||
			strings.HasPrefix(id, "API-err-") ||
			strings.HasPrefix(id, "API-ver-") ||
			strings.HasPrefix(id, "CFG-") ||
			strings.HasPrefix(id, "TEST-")
	case "engineering":
		return strings.HasPrefix(id, "MAKE-") ||
			strings.HasPrefix(id, "TOOL-") ||
			strings.HasPrefix(id, "CI-") ||
			strings.HasPrefix(id, "ENV-") ||
			strings.HasPrefix(id, "COLLAB-")
	case "adr":
		return strings.HasPrefix(id, "ADR-")
	default:
		return true
	}
}

func ruleComponentsInstalled(line string, installed map[string]bool) bool {
	if postgresWordRE.MatchString(line) || pgWordRE.MatchString(line) {
		if !installed["postgres"] {
			return false
		}
	}
	if redisWordRE.MatchString(line) && !installed["redis"] {
		return false
	}
	if rocketWordRE.MatchString(line) && !installed["rocketmq"] {
		return false
	}
	if componentRE["outbox"].MatchString(line) && !installed["rocketmq"] {
		return false
	}
	if componentRE["sqlc"].MatchString(line) && !installed["sqlc"] {
		return false
	}
	if componentRE["goose"].MatchString(line) && !installed["sqlc"] {
		return false
	}
	if componentRE["grpc-client"].MatchString(line) && !installed["grpc-client"] {
		return false
	}
	return true
}

func collapseBlankLines(value string) string {
	lines := strings.Split(value, "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			if blank || len(out) == 0 {
				continue
			}
			blank = true
			out = append(out, "")
			continue
		}
		blank = false
		out = append(out, strings.TrimRight(line, " \t"))
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}
