package desktop_test

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The desktop app sends nothing anywhere (spec #71): no telemetry and no
// third-party crash reporting. This guards the Go module and the
// frontend's installed packages against an SDK that would.
var reporting = regexp.MustCompile(`(?i)sentry|bugsnag|rollbar|posthog|segment|amplitude|mixpanel|datadog|newrelic|honeybadger|crashlytics|appcenter|telemetry`)

func TestNoTelemetryOrCrashReportingDependency(t *testing.T) {
	gomod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(gomod), "\n") {
		if reporting.MatchString(line) {
			t.Errorf("go.mod: %s", strings.TrimSpace(line))
		}
	}

	lock, err := os.ReadFile("../../desktop/frontend/package-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	var npm struct {
		Packages map[string]json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(lock, &npm); err != nil {
		t.Fatal(err)
	}
	if len(npm.Packages) == 0 {
		t.Fatal("package-lock.json lists no packages")
	}
	for path := range npm.Packages {
		if reporting.MatchString(path) {
			t.Errorf("package-lock.json installs %s", path)
		}
	}
}
