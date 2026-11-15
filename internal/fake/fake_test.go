package fake_test

import (
	"context"
	"testing"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/fake"
)

// Like GitHub, the fake refuses a sub-issue that already has a parent,
// wherever it scripted that issue: on a board or by SetIssue.
func TestAddSubIssueRefusesAChildThatAlreadyHasAParent(t *testing.T) {
	auth := app.Auth{Host: "github.com", Token: "tok"}
	parent := app.Item{ContentID: "I_parent", Kind: app.KindIssue, Repo: "acme/web", Number: 1}
	child := app.Item{ContentID: "I_child", Kind: app.KindIssue, Repo: "acme/web", Number: 2,
		Parent: &app.IssueRef{Repo: "acme/web", Number: 3}}
	for _, tc := range []struct {
		name   string
		script func(*fake.GitHub)
	}{
		{"standalone issue", func(g *fake.GitHub) { g.SetIssue(auth.Host, auth.Token, child) }},
		{"board item", func(g *fake.GitHub) {
			child := child
			child.ID = "PVTI_child"
			g.SetBoard(auth.Host, auth.Token, app.Board{Project: app.Project{Owner: "acme", Number: 1}, Items: []app.Item{child}})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := fake.NewGitHub()
			g.SetIssue(auth.Host, auth.Token, parent)
			tc.script(g)

			if err := g.AddSubIssue(context.Background(), auth, parent.ContentID, child.ContentID); err == nil {
				t.Fatal("AddSubIssue succeeded, want a refusal")
			}
			got, err := g.Item(context.Background(), auth, child.Repo, child.Number)
			if err != nil {
				t.Fatal(err)
			}
			if got.Parent == nil || got.Parent.Key() != "acme/web#3" {
				t.Errorf("child parent = %v, want still acme/web#3", got.Parent)
			}
		})
	}
}
