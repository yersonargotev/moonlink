package desktop_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/desktop"
)

func TestConversationShowsTheRenderedDescriptionEntriesAndRelatedPullRequests(t *testing.T) {
	a, _, gh := healthyMachine(t)
	at := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	gh.SetConversation("github.com", "tok-acme", "acme/web", 18, app.Conversation{
		Kind: app.KindIssue, Title: "Fix login", URL: "https://github.com/acme/web/issues/18",
		Description: app.Message{ID: "I_1", Author: "bob", Association: "MEMBER", CreatedAt: at, Edited: true,
			Body: "Login **fails**.", BodyHTML: `<p dir="auto">Login <strong>fails</strong>.</p>`,
			URL: "https://github.com/acme/web/issues/18", Reactions: []app.Reaction{{Content: "THUMBS_UP", Count: 3}}},
		Entries: []app.Entry{
			{Message: app.Message{ID: "IC_1", Author: "eve", Association: "NONE", CreatedAt: at.Add(time.Hour),
				Body: "Buy now", BodyHTML: `<p dir="auto">Buy now</p>`, URL: "https://github.com/acme/web/issues/18#issuecomment-1",
				Hidden: true, HiddenReason: "spam"}},
		},
	})
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.Conversation(context.Background(), project("acme/12"), "acme/web#18")
	if err != nil {
		t.Fatal(err)
	}

	want := desktop.Conversation{
		Ref: "acme/web#18", Title: "Fix login", URL: "https://github.com/acme/web/issues/18",
		Description: desktop.Message{ID: "I_1", Author: "bob", Association: "member", CreatedAt: "2026-01-02T10:00:00Z", Edited: true,
			BodyHTML: `<p dir="auto">Login <strong>fails</strong>.</p>`, URL: "https://github.com/acme/web/issues/18", Reactions: "👍 3",
			ReviewThreads: []desktop.ReviewThread{}},
		Entries: []desktop.Message{{ID: "IC_1", Author: "eve", CreatedAt: "2026-01-02T11:00:00Z",
			BodyHTML: `<p dir="auto">Buy now</p>`, URL: "https://github.com/acme/web/issues/18#issuecomment-1",
			Hidden: true, HiddenLabel: "hidden: spam", ReviewThreads: []desktop.ReviewThread{}}},
		PullRequests: []desktop.RelatedPull{{Ref: "acme/web#21", Title: "Fix login redirect", URL: "https://github.com/acme/web/pull/21", State: "open"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Conversation =\n%+v\nwant\n%+v", got, want)
	}
}

func TestConversationWithoutEntriesOrPullRequestsHasEmptyLists(t *testing.T) {
	a, _, gh := healthyMachine(t)
	gh.SetConversation("github.com", "tok-acme", "acme/api", 5, app.Conversation{Kind: app.KindIssue, Title: "Rate limit search",
		Description: app.Message{Author: "alice"}})
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.Conversation(context.Background(), project("acme/12"), "acme/api#5")
	if err != nil {
		t.Fatal(err)
	}

	if got.Entries == nil || got.PullRequests == nil || len(got.Entries)+len(got.PullRequests) != 0 {
		t.Errorf("entries %#v, pull requests %#v; want both empty and non-nil", got.Entries, got.PullRequests)
	}
}

func TestConversationReportsWhyItCouldNotBeRead(t *testing.T) {
	a, _, gh := healthyMachine(t)
	gh.FailMutation("Conversation", errors.New("rate limited"))

	_, err := desktop.New(a).Conversation(context.Background(), project("acme/12"), "acme/web#18")

	if err == nil || !strings.Contains(err.Error(), "acme/web#18") || !strings.Contains(err.Error(), "rate limited") {
		t.Errorf("err = %v, want it to name the item and the cause", err)
	}
}
