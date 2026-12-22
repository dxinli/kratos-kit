package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const metaHeader = `# kratos-kit 项目元数据：由 kratos-kit 唯一写入，人与 agent 只读，不要手工编辑。
# 本文件记录项目当前已生成的应用与已安装的组件；未登记的组件尚未安装。
# docs/ 描述当前项目文档（生成后在显式渲染时更新）；组件相关的目录、配置与规则仅在对应组件安装后适用。
# 查看现状：kratos-kit app list / kratos-kit app component list [<app>]
`

// TestExecuteWithProjectInitDrivesRegistry proves project init works through
// the root seam: the registry lands in the project the command ran in, and
// the summary reports the registration.
func TestExecuteWithProjectInitDrivesRegistry(t *testing.T) {
	root := t.TempDir()
	writeMainFixture(t, root, "go.mod", "module example.com/xianke\n\ngo 1.27.4\n")
	writeMainFixture(t, root, "app/service/fulfillment/configs/config.yaml", "server:\n  grpc:\n    address: \"127.0.0.1:9004\"\n")
	writeMainFixture(t, root, "deploy/compose/services/fulfillment.yml", "image: layout/fulfillment\n")
	t.Chdir(root)

	var stdout, stderr strings.Builder
	code := executeWith([]string{"project", "init"}, &stdout, &stderr, NewDeps())
	if code != 0 {
		t.Fatalf("project init exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	want := metaHeader + `schema = 1

[project]
name = "xianke"
layout = "builtin"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "layout/fulfillment"
`
	data, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read kratos-kit.toml: %v", err)
	}
	if string(data) != want {
		t.Errorf("kratos-kit.toml =\n%s\nwant\n%s", data, want)
	}
	if !strings.Contains(stdout.String(), "Project: xianke") {
		t.Errorf("summary = %q, want the project reported", stdout.String())
	}
}

// TestExecuteWithProjectInitRefusesExistingRegistry pins the refusal through
// the root seam: a second init errors without touching the existing file.
func TestExecuteWithProjectInitRefusesExistingRegistry(t *testing.T) {
	root := t.TempDir()
	writeMainFixture(t, root, "go.mod", "module example.com/xianke\n\ngo 1.27.4\n")
	writeMainFixture(t, root, "app/service/fulfillment/configs/config.yaml", "server:\n  grpc:\n    address: \"127.0.0.1:9004\"\n")
	t.Chdir(root)

	for i := range 2 {
		var stdout, stderr strings.Builder
		code := executeWith([]string{"project", "init"}, &stdout, &stderr, NewDeps())
		if i == 0 && code != 0 {
			t.Fatalf("first project init exit code = %d, want 0; stderr:\n%s", code, stderr.String())
		}
		if i == 1 && code == 0 {
			t.Fatal("second project init succeeded, want refusal")
		}
		if i == 1 && !strings.Contains(stderr.String(), "already exists") {
			t.Errorf("second init stderr = %q, want an already-exists refusal", stderr.String())
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read kratos-kit.toml: %v", err)
	}
	if !strings.Contains(string(data), "name = \"xianke\"") {
		t.Errorf("registry = %s, want the project registered once", data)
	}
}

// TestExecuteWithAppListAfterProjectInit proves the end-to-end flow of
// ticket #21: new-style registration then listing apps through the root seam.
func TestExecuteWithAppListAfterProjectInit(t *testing.T) {
	root := t.TempDir()
	writeMainFixture(t, root, "go.mod", "module example.com/xianke\n\ngo 1.27.4\n")
	writeMainFixture(t, root, "app/service/fulfillment/configs/config.yaml", "server:\n  grpc:\n    address: \"127.0.0.1:9004\"\n")
	writeMainFixture(t, root, "deploy/compose/services/fulfillment.yml", "image: layout/fulfillment\n")
	writeMainFixture(t, root, "app/interface/staff/configs/config.yaml", "server:\n  http:\n    address: \"127.0.0.1:8081\"\n")
	t.Chdir(root)

	var initStdout, initStderr strings.Builder
	if code := executeWith([]string{"project", "init"}, &initStdout, &initStderr, NewDeps()); code != 0 {
		t.Fatalf("project init exit code = %d, want 0; stderr:\n%s", code, initStderr.String())
	}

	var stdout, stderr strings.Builder
	code := executeWith([]string{"app", "list"}, &stdout, &stderr, Deps{
		ToolRunner: &fakeToolRunner{},
	})
	if code != 0 {
		t.Fatalf("app list exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "fulfillment") || !strings.Contains(stdout.String(), "staff") {
		t.Errorf("app list = %q, want both apps listed", stdout.String())
	}

	var listStderr strings.Builder
	if code := executeWith([]string{"app", "list", "--check"}, &stdout, &listStderr, NewDeps()); code != 0 {
		t.Fatalf("app list --check exit code = %d, want 0; stderr:\n%s", code, listStderr.String())
	}
}

// TestExecuteWithAppListWithoutMetadataHintsProjectInit pins the hint error
// for commands that need the registry but find none: they must not create it.
func TestExecuteWithAppListWithoutMetadataHintsProjectInit(t *testing.T) {
	root := t.TempDir()
	writeMainFixture(t, root, "go.mod", "module example.com/xianke\n\ngo 1.27.4\n")
	t.Chdir(root)

	var stdout, stderr strings.Builder
	code := executeWith([]string{"app", "list"}, &stdout, &stderr, NewDeps())
	if code == 0 {
		t.Fatal("app list without metadata succeeded, want an error")
	}
	if !strings.Contains(stderr.String(), "project init") {
		t.Errorf("stderr = %q, want a project init hint", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(root, "kratos-kit.toml")); err == nil {
		t.Fatal("app list created the registry itself")
	}
}
