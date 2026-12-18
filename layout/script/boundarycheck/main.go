// Command boundarycheck enforces the app import boundaries from
// docs/agents/rules/coding.md §1.2: cross-service internal isolation and
// per-layer dependency direction. Generated files and third-party libraries
// are not restricted.
package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var generatedRE = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.\r?$`)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	violations, err := check(root)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "boundary: %v\n", err)
		os.Exit(1)
	}
	if len(violations) > 0 {
		for _, v := range violations {
			_, _ = fmt.Fprintln(os.Stderr, "boundary: "+v)
		}
		os.Exit(1)
	}
	_, _ = fmt.Fprintln(os.Stdout, "boundary-check: OK")
}

type source struct {
	rel   string
	kind  string // service / admin / interface
	svc   string
	layer string // cmd / server / service / biz / data; empty when only the service boundary applies
}

func check(root string) ([]string, error) {
	module, err := readModule(root)
	if err != nil {
		return nil, err
	}
	appRoot := filepath.Join(root, "app")
	if _, err := os.Stat(appRoot); os.IsNotExist(err) { //nolint:gosec // 检查仓库自身的 app 目录，root 由 make 目标传入
		return nil, nil
	}
	var violations []string
	err = filepath.WalkDir(appRoot, func(path string, d fs.DirEntry, err error) error { //nolint:gosec // 遍历仓库自身的 app 目录
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		src, ok := classifySource(filepath.ToSlash(rel))
		if !ok {
			return nil
		}
		imports, err := fileImports(path)
		if err != nil {
			return fmt.Errorf("%s: %w", src.rel, err)
		}
		for _, imp := range imports {
			if imp != module && !strings.HasPrefix(imp, module+"/") {
				continue
			}
			violations = append(violations, checkImport(src, imp, module)...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return violations, nil
}

func readModule(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod")) //nolint:gosec // 读取仓库自身的 go.mod
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			module := fields[1]
			if unquoted, err := strconv.Unquote(module); err == nil {
				return unquoted, nil
			}
			return module, nil
		}
	}
	return "", fmt.Errorf("go.mod has no module directive")
}

func classifySource(rel string) (source, bool) {
	parts := strings.Split(rel, "/")
	if len(parts) < 4 || parts[0] != "app" {
		return source{}, false
	}
	src := source{rel: rel, kind: parts[1], svc: parts[2]}
	switch {
	case parts[3] == "cmd":
		src.layer = "cmd"
	case len(parts) >= 5 && parts[3] == "internal":
		switch parts[4] {
		case "server", "service", "biz", "data":
			src.layer = parts[4]
		}
	}
	return src, true
}

func fileImports(path string) ([]string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // 读取 WalkDir 枚举到的仓库内 Go 文件
	if err != nil {
		return nil, err
	}
	if generatedRE.Match(data) {
		return nil, nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, data, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	imports := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		imp, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("import path %s: %w", spec.Path.Value, err)
		}
		imports = append(imports, imp)
	}
	return imports, nil
}

func checkImport(src source, imp, module string) []string {
	rel := strings.TrimPrefix(strings.TrimPrefix(imp, module), "/")
	if kind, svc, ok := appInternal(rel); ok {
		if kind != src.kind || svc != src.svc {
			return []string{fmt.Sprintf("%s: 跨服务 import 了 %s", src.rel, rel)}
		}
		if src.layer == "" {
			return nil
		}
		rest := strings.TrimPrefix(rel, "app/"+kind+"/"+svc+"/internal/")
		rootPkg, _, _ := strings.Cut(rest, "/")
		if rootPkg == src.layer || allowsSameApp(src, rootPkg) {
			return nil
		}
		return []string{notAllowed(src, imp)}
	}
	if src.layer == "" {
		return nil
	}
	switch {
	case rel == "pkg" || strings.HasPrefix(rel, "pkg/"):
		if src.layer != "cmd" {
			return nil
		}
	case strings.HasPrefix(rel, "api/"):
		apiSvc, _, _ := strings.Cut(strings.TrimPrefix(rel, "api/"), "/")
		if allowsAPI(src, apiSvc) {
			return nil
		}
	case strings.HasPrefix(rel, "app/"+src.kind+"/"+src.svc+"/"+src.layer):
		return nil
	}
	return []string{notAllowed(src, imp)}
}

func appInternal(rel string) (kind, svc string, ok bool) {
	parts := strings.Split(rel, "/")
	if len(parts) < 5 || parts[0] != "app" || parts[3] != "internal" {
		return "", "", false
	}
	return parts[1], parts[2], true
}

func allowsSameApp(src source, pkg string) bool {
	switch src.layer {
	case "cmd":
		switch pkg {
		case "conf", "server", "service", "biz", "data", "observability":
			return true
		}
	case "server":
		switch pkg {
		case "conf", "service", "observability":
			return true
		}
	case "service":
		return pkg == "biz"
	case "data":
		switch pkg {
		case "biz", "conf":
			return true
		}
	}
	return false
}

func allowsAPI(src source, apiSvc string) bool {
	switch src.layer {
	case "server", "service", "biz":
		return apiSvc == src.svc
	case "data":
		return src.kind == "interface"
	}
	return false
}

func notAllowed(src source, imp string) string {
	return fmt.Sprintf("%s: import %q 不在 %s 层允许的项目内依赖中（允许：%s）",
		src.rel, imp, src.layer, allowedDescription(src))
}

func allowedDescription(src source) string {
	switch src.layer {
	case "cmd":
		return "本层包、conf、各层 ProviderSet、observability"
	case "server":
		return "本层包、本服务 api、service、conf、observability、pkg"
	case "service":
		return "本层包、本服务 api、biz、pkg"
	case "biz":
		return "本层包、本服务 api、pkg"
	case "data":
		if src.kind == "interface" {
			return "本层包、biz、conf、pkg、下游 api"
		}
		return "本层包、biz、conf、pkg"
	}
	return "无"
}
