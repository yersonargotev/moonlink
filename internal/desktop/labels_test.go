package desktop_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// Issue and pull request rows carry their Labels, name and color in
// GitHub's order, related pull requests included; an empty list when none.
func TestListRowsCarryLabels(t *testing.T) {
	a, _, gh := healthyMachine(t)
	gh.SetBoard("github.com", "tok-acme", fake.LabelsBoard("alice-acme"))
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}
	bug := desktop.Label{Name: "bug", Color: "d73a4a"}

	issues, err := s.Issues(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]desktop.Label{}
	for _, r := range issues.Rows {
		got[r.Ref] = r.Labels
	}
	pulls, err := s.PullRequests(context.Background(), project("acme/12"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range pulls.Rows {
		got[r.Ref] = r.Labels
	}

	none := []desktop.Label{}
	want := map[string][]desktop.Label{
		"acme/web#18": {bug, {Name: "good first issue", Color: "7057ff"}}, "acme/api#5": none, "acme/web#30": none, "acme/api#2": none,
		"acme/web#21": {bug}, "acme/web#22": none, "acme/api#19": none, "acme/api#7": none, "acme/web#23": none,
		"acme/web#40": {{Name: "security", Color: "ee0701"}}, "acme/api#41": none,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("labels by row =\n%v\nwant\n%v", got, want)
	}
}
