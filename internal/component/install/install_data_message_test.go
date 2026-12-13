package install

import (
	"strings"
	"testing"
)

// TestInstallCreatesDataMessageOnDemand pins ADR-0004 at the engine level: the
// app skeleton has no Data type, so the first data component brings the shared
// message and the Bootstrap field, and a second data component only appends
// its field.
func TestInstallCreatesDataMessageOnDemand(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	before := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	if strings.Contains(before, "message Data") {
		t.Fatalf("fixture skeleton already has a Data message:\n%s", before)
	}
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("install postgres: %v", err)
	}
	shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	for _, want := range []string{
		"message Data {",
		"  // kratos-kit:conf-fields",
		"  Database database = 1 [(buf.validate.field).required = true];",
		"  Data data = 2 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(shared, want) {
			t.Errorf("conf.proto lacks %q:\n%s", want, shared)
		}
	}
	// The Data message sits after Bootstrap and Server, and the conf-messages
	// anchor stays above it so later components can find the insertion point.
	if strings.Index(shared, "message Bootstrap") > strings.Index(shared, "message Data") {
		t.Errorf("Data message is not after Bootstrap:\n%s", shared)
	}
	if strings.Index(shared, "kratos-kit:conf-messages") > strings.Index(shared, "message Data") {
		t.Errorf("conf-messages marker is not above the Data message:\n%s", shared)
	}

	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("install redis: %v", err)
	}
	shared = mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
	if got := strings.Count(shared, "message Data {"); got != 1 {
		t.Fatalf("conf.proto declares Data %d times, want 1:\n%s", got, shared)
	}
	if got := strings.Count(shared, "  Data data = 2 [(buf.validate.field).required = true];"); got != 1 {
		t.Fatalf("Bootstrap declares Data data 2 %d times, want 1:\n%s", got, shared)
	}
	if !strings.Contains(shared, "  Redis redis = 2 [(buf.validate.field).required = true];") {
		t.Errorf("conf.proto lacks the redis field:\n%s", shared)
	}
}

// TestInstallCreatesDataMessageOncePerRun installs both data components in one
// run and asserts the message is planned once, whichever component order the
// plan lists.
func TestInstallCreatesDataMessageOncePerRun(t *testing.T) {
	for _, order := range [][]string{{"postgres", "redis"}, {"redis", "postgres"}} {
		t.Run(strings.Join(order, "-then-"), func(t *testing.T) {
			root := newFixtureApp(t, "fulfillment")
			if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, order...)); err != nil {
				t.Fatalf("install %v: %v", order, err)
			}
			shared := mustRead(t, root, "app/service/fulfillment/internal/conf/conf.proto")
			if got := strings.Count(shared, "message Data {"); got != 1 {
				t.Fatalf("conf.proto declares Data %d times, want 1:\n%s", got, shared)
			}
			for _, want := range []string{
				"  Database database = 1 [(buf.validate.field).required = true];",
				"  Redis redis = 2 [(buf.validate.field).required = true];",
			} {
				if !strings.Contains(shared, want) {
					t.Errorf("conf.proto lacks %q:\n%s", want, shared)
				}
			}
		})
	}
}

// TestInstallKeepsExistingDataMessage installs into an app whose shared
// conf.proto still carries the old skeleton's empty Data message: the message
// is not created again and the component field lands inside it.
func TestInstallKeepsExistingDataMessage(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	path := "app/service/fulfillment/internal/conf/conf.proto"
	old := mustRead(t, root, path)
	old = strings.Replace(old, "// kratos-kit:conf-messages\n", "message Data {\n  // kratos-kit:conf-fields\n}\n", 1)
	writeFixtureFile(t, root, path, old)
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("install postgres: %v", err)
	}
	shared := mustRead(t, root, path)
	if got := strings.Count(shared, "message Data {"); got != 1 {
		t.Fatalf("conf.proto declares Data %d times, want 1:\n%s", got, shared)
	}
	if strings.Count(shared, "  // kratos-kit:conf-fields") != 1 {
		t.Fatalf("conf-fields marker not unique:\n%s", shared)
	}
	if !strings.Contains(shared, "  Database database = 1 [(buf.validate.field).required = true];") {
		t.Errorf("conf.proto lacks the Database field:\n%s", shared)
	}
}

// TestInstallUpgradesUnvalidatedDataField covers an app written before Data
// became required: install rewrites the existing Bootstrap field in place
// instead of appending a second field.
func TestInstallUpgradesUnvalidatedDataField(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	path := "app/service/fulfillment/internal/conf/conf.proto"
	old := mustRead(t, root, path)
	old = strings.Replace(old, "// kratos-kit:bootstrap-data\n",
		"// kratos-kit:bootstrap-data\n  // 旧注释\n  Data data = 2;\n", 1)
	writeFixtureFile(t, root, path, old)
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("install postgres: %v", err)
	}
	shared := mustRead(t, root, path)
	if got := strings.Count(shared, "Data data = 2"); got != 1 {
		t.Fatalf("Bootstrap declares Data data 2 %d times, want 1:\n%s", got, shared)
	}
	if !strings.Contains(shared, "Data data = 2 [(buf.validate.field).required = true];") {
		t.Errorf("Data field did not gain the required rule:\n%s", shared)
	}
	if strings.Contains(shared, "旧注释") {
		t.Errorf("obsolete field comment survived the upgrade:\n%s", shared)
	}
}

// TestInstallWithoutConfMessagesMarkerFails reports a shared conf.proto that
// carries the seam protocol but no conf-messages anchor as a clear error
// instead of silently leaving Bootstrap without a Data field.
func TestInstallWithoutConfMessagesMarkerFails(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	path := "app/service/fulfillment/internal/conf/conf.proto"
	edited := strings.Replace(mustRead(t, root, path), "// kratos-kit:conf-messages\n", "", 1)
	writeFixtureFile(t, root, path, edited)
	err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres"))
	if err == nil || !strings.Contains(err.Error(), "conf-messages") {
		t.Fatalf("install error = %v, want a conf-messages marker error", err)
	}
	if got := mustRead(t, root, path); got != edited {
		t.Errorf("failed install rewrote conf.proto")
	}
}
