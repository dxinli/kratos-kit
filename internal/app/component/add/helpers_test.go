package add_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// runCommand runs one integration command with a bounded duration and returns
// combined output.
func runCommand(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// integrationTools lists the tools each layer's generation needs. Both layers
// use the project-level Go/gRPC template; the interface proto additionally
// carries google.api.http, so it needs the HTTP plugin.
func integrationTools(layer string) []string {
	tools := []string{"buf", "protoc-gen-go", "protoc-gen-go-grpc"}
	if layer == layerInterface {
		return append(tools, "protoc-gen-go-http")
	}
	return tools
}

// looksLikeMissingDependencies reports whether an error is an environment
// limitation (offline cache, proxy, or missing sums) rather than a generator
// failure. The integration test skips those instead of reporting a pass.
func looksLikeMissingDependencies(output string) bool {
	for _, needle := range []string{
		"missing go.sum entry",
		"module lookup disabled",
		"cannot find module",
		"no required module provides package",
		"dial tcp",
		"connection refused",
		"i/o timeout",
		"proxyconnect",
		"GOPROXY",
		"reading https://",
	} {
		if strings.Contains(output, needle) {
			return true
		}
	}
	return false
}
