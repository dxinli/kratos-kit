package app_test

import "testing"

func TestNewRequiresExactlyOneLayer(t *testing.T) {
	newTestProject(t, "github.com/example/demo-project")

	t.Run("missing layer", func(t *testing.T) {
		_, stderr, code := run(t, "new", "demo")
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "--service")
		assertContains(t, stderr, "--interface")
	})

	t.Run("both layers", func(t *testing.T) {
		_, stderr, code := run(t, "new", "demo", "--service", "--interface")
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "mutually exclusive")
	})
}

func TestNewRejectsIrrelevantPortFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"service with http port", []string{"new", "demo", "--service", "--http-port", "8081"}, "--http-port"},
		{"interface with grpc port", []string{"new", "demo", "--interface", "--grpc-port", "9001"}, "--grpc-port"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newTestProject(t, "github.com/example/demo-project")
			_, stderr, code := run(t, tc.args...)
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			assertContains(t, stderr, tc.want)
		})
	}
}

func TestNewInterfaceIsNotImplemented(t *testing.T) {
	newTestProject(t, "github.com/example/demo-project")

	_, stderr, code := run(t, "new", "demo", "--interface")
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	assertContains(t, stderr, "interface apps are not implemented yet")
	assertMissing(t, mustGetwd(t), "app/interface/demo")
}

func TestNewRejectsInvalidName(t *testing.T) {
	newTestProject(t, "github.com/example/demo-project")

	_, stderr, code := run(t, "new", "Bad_Name", "--service")
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	assertContains(t, stderr, "invalid app name")
	assertContains(t, stderr, "^[a-z][a-z0-9-]*$")
	assertMissing(t, mustGetwd(t), "app/service/Bad_Name")
}
