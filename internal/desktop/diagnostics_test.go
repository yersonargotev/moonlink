package desktop_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/cli"
	"github.com/yersonargotev/moonlink/internal/desktop"
)

func TestCopyDiagnosticsCopiesTheDoctorReport(t *testing.T) {
	a, sys, _ := healthyMachine(t)
	var report, stderr bytes.Buffer
	cli.Run(context.Background(), a, []string{"doctor"}, strings.NewReader(""), &report, &stderr)

	if err := desktop.New(a).CopyDiagnostics(context.Background()); err != nil {
		t.Fatal(err)
	}

	copied := sys.Copied()
	if len(copied) != 1 || copied[0] != report.String() {
		t.Fatalf("copied %q, want the moonlink doctor report %q", copied, report.String())
	}
	if !strings.Contains(copied[0], "work (alice-acme on github.com)") {
		t.Errorf("report %q does not name the work profile", copied[0])
	}
}

func TestCopyDiagnosticsWithoutAConfigCopiesWhatDoctorSays(t *testing.T) {
	a, sys, _ := healthyMachine(t)
	if err := sys.Remove(sys.ConfigDir() + "/moonlink/config.yaml"); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cli.Run(context.Background(), a, []string{"doctor"}, strings.NewReader(""), &stdout, &stderr)

	if err := desktop.New(a).CopyDiagnostics(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := stdout.String() + stderr.String()
	if copied := sys.Copied(); len(copied) != 1 || copied[0] != want || !strings.HasPrefix(want, "Error: ") {
		t.Fatalf("copied %q, want what moonlink doctor prints, %q", copied, want)
	}
}
