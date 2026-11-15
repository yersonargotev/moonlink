package cli_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/fake"
)

func decode[T any](t *testing.T, out string) T {
	t.Helper()
	var v T
	dec := json.NewDecoder(strings.NewReader(out))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode %T: %v\n%s", v, err, out)
	}
	if dec.More() {
		t.Fatalf("more than one JSON document:\n%s", out)
	}
	return v
}

type assignedJSON struct {
	Key       string   `json:"key"`
	URL       string   `json:"url"`
	User      string   `json:"user"`
	Changed   bool     `json:"changed"`
	Assignees []string `json:"assignees"`
}

func TestIssueAssignJSONReportsTheAssigneesAfterwards(t *testing.T) {
	a, _ := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "assign", "acme/web#30", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	got := decode[assignedJSON](t, out)
	if got.Key != "acme/web#30" || got.User != "alice-acme" || !got.Changed || !slices.Equal(got.Assignees, []string{"alice-acme"}) || got.URL == "" {
		t.Fatalf("assignment = %+v", got)
	}
}

func TestIssueAssignJSONWhenAlreadyAssignedSaysUnchanged(t *testing.T) {
	a, gh := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "assign", "acme/web#18", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	got := decode[assignedJSON](t, out)
	if got.Changed || got.User != "alice-acme" || len(got.Assignees) == 0 {
		t.Fatalf("assignment = %+v, want unchanged with its assignees", got)
	}
	if m := gh.Mutations(); len(m) != 0 {
		t.Errorf("mutations = %q, want none", m)
	}
}

func TestIssueCommentJSONReportsThePostedComment(t *testing.T) {
	a, _ := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "comment", "acme/web#18", "--body", "On it", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	got := decode[struct {
		Key       string    `json:"key"`
		ID        string    `json:"id"`
		Author    string    `json:"author"`
		CreatedAt time.Time `json:"createdAt"`
		Body      string    `json:"body"`
		URL       string    `json:"url"`
	}](t, out)
	if got.Key != "acme/web#18" || got.ID != "IC_1" || got.Author != "alice-acme" || !got.CreatedAt.Equal(fake.Epoch) ||
		got.Body != "On it" || got.URL != "https://github.com/acme/web/issues/18#issuecomment-1" {
		t.Fatalf("comment = %+v", got)
	}
}

func TestPRAssignJSONHasTheIssueAssignShape(t *testing.T) {
	a, _ := roadmapApp(t)

	code, out, errOut := runApp(t, a, "pr", "assign", "acme/web#23", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	got := decode[assignedJSON](t, out)
	want := assignedJSON{Key: "acme/web#23", URL: "https://github.com/acme/web/pull/23", User: "alice-acme", Changed: true, Assignees: []string{"alice-acme"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("assignment = %+v, want %+v", got, want)
	}

	_, out, _ = runApp(t, a, "pr", "assign", "acme/web#23", "--json")
	if got := decode[assignedJSON](t, out); got.Changed || !slices.Equal(got.Assignees, []string{"alice-acme"}) {
		t.Fatalf("second assignment = %+v, want unchanged", got)
	}
}

func TestPRCommentJSONHasTheIssueCommentShape(t *testing.T) {
	a, _ := roadmapApp(t)

	code, out, errOut := runApp(t, a, "pr", "comment", "acme/web#21", "--body", "Looks good", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	type commentJSON struct {
		Key       string    `json:"key"`
		ID        string    `json:"id"`
		Author    string    `json:"author"`
		CreatedAt time.Time `json:"createdAt"`
		Body      string    `json:"body"`
		URL       string    `json:"url"`
	}
	got := decode[commentJSON](t, out)
	want := commentJSON{Key: "acme/web#21", ID: "IC_1", Author: "alice-acme", CreatedAt: fake.Epoch, Body: "Looks good",
		URL: "https://github.com/acme/web/pull/21#issuecomment-1"}
	if got.Key != want.Key || got.ID != want.ID || got.Author != want.Author || !got.CreatedAt.Equal(want.CreatedAt) ||
		got.Body != want.Body || got.URL != want.URL {
		t.Fatalf("comment = %+v, want %+v", got, want)
	}
}

func TestIssueStatusJSONReportsTheItemWithItsNewStatus(t *testing.T) {
	a, _ := roadmapApp(t)

	code, out, errOut := runApp(t, a, "issue", "status", "acme/web#18", "done", "--project", "acme/12", "--json")

	if code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errOut)
	}
	var got listedItem
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got.Key != "acme/web#18" || got.Status != "Done" || got.Project != "acme/12" {
		t.Fatalf("item = %+v, want acme/web#18 with Status Done in acme/12", got)
	}
	// The same item as `issue list --json` shows afterwards.
	_, listed, _ := runApp(t, a, "issue", "list", "--project", "acme/12", "--all", "--json")
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(listed), &items); err != nil {
		t.Fatal(err)
	}
	var want, have any
	_ = json.Unmarshal([]byte(out), &have)
	found := false
	for _, raw := range items {
		_ = json.Unmarshal(raw, &want)
		if reflect.DeepEqual(want, have) {
			found = true
		}
	}
	if !found {
		t.Fatalf("status --json is not an item of list --json:\n%s\nlist:\n%s", out, listed)
	}
}

func TestWritesWithJSONPrintNothingOnFailure(t *testing.T) {
	boom := errors.New("HTTP 502")
	for name, tc := range map[string]struct {
		fail func(*fake.GitHub)
		args []string
	}{
		"assign":                      {func(gh *fake.GitHub) { gh.FailMutation("AddAssignee", boom) }, []string{"issue", "assign", "acme/web#30", "--json"}},
		"comment":                     {func(gh *fake.GitHub) { gh.FailMutation("AddComment", boom) }, []string{"issue", "comment", "acme/web#18", "--body", "x", "--json"}},
		"status":                      {func(gh *fake.GitHub) { gh.FailStatusChanges(boom) }, []string{"issue", "status", "acme/web#18", "Done", "--project", "acme/12", "--json"}},
		"status of an unknown option": {func(*fake.GitHub) {}, []string{"issue", "status", "acme/web#18", "Nope", "--project", "acme/12", "--json"}},
	} {
		t.Run(name, func(t *testing.T) {
			a, gh := roadmapApp(t)
			tc.fail(gh)

			code, out, errOut := runApp(t, a, tc.args...)

			if code == 0 || out != "" || errOut == "" {
				t.Fatalf("exit %d, stdout %q, stderr %q; want a failure with empty stdout", code, out, errOut)
			}
		})
	}
}
