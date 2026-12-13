package desktop_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
	"github.com/yersonargotev/moonlink/internal/fake"
)

func TestConversationOfAPullRequestHoldsItsReviewsInOrderWithTheirReviewThreads(t *testing.T) {
	a, _, gh := healthyMachine(t)
	gh.SetConversation("github.com", "tok-acme", "acme/web", 21, fake.PullRequestConversation())
	s := desktop.New(a)
	if _, err := s.Sidebar(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := s.Conversation(context.Background(), project("acme/12"), "acme/web#21")
	if err != nil {
		t.Fatal(err)
	}

	var authors, verdicts []string
	for _, e := range got.Entries {
		authors, verdicts = append(authors, e.Author), append(verdicts, e.Review)
	}
	if want := []string{"bob", "carol", "bob", "dave"}; !reflect.DeepEqual(authors, want) {
		t.Errorf("entries by %v, want %v", authors, want)
	}
	if want := []string{"changes requested", "", "approved", "commented"}; !reflect.DeepEqual(verdicts, want) {
		t.Errorf("verdicts %q, want %q", verdicts, want)
	}
	if got.Description.Review != "" || got.Description.ReviewThreads == nil || len(got.Description.ReviewThreads) != 0 {
		t.Errorf("description = %+v, want no verdict and an empty, non-nil list of review threads", got.Description)
	}
	if n := len(got.Entries[1].ReviewThreads) + len(got.Entries[2].ReviewThreads); n != 0 || got.Entries[2].ReviewThreads == nil {
		t.Errorf("a comment and a review without threads hold %d review threads, want an empty list", n)
	}

	threads := got.Entries[0].ReviewThreads
	if len(threads) != 2 {
		t.Fatalf("bob's first review opened %d review threads, want 2", len(threads))
	}
	first := threads[0]
	if first.ID != "PRRT_1" || first.Anchor != "auth/session.go:42" || first.Resolved || first.Outdated || first.Folded {
		t.Errorf("first review thread = %+v, want PRRT_1 at auth/session.go:42, open and unfolded", first)
	}
	// The diff hunk's header, then its last four lines, as the TUI shows it.
	if want := []string{
		"@@ -38,6 +38,6 @@ func setSession(w http.ResponseWriter, s Session) {",
		"     http.SetCookie(w, &http.Cookie{",
		"         Name:  \"session\",",
		"-        Path:  \"/api\",",
		"+        Path:  \"/\",",
	}; !reflect.DeepEqual(first.Diff, want) {
		t.Errorf("diff = %q, want %q", first.Diff, want)
	}
	var commenters []string
	for _, c := range first.Comments {
		commenters = append(commenters, c.Author)
	}
	if want := []string{"bob", "eve", "alice"}; !reflect.DeepEqual(commenters, want) {
		t.Errorf("comments by %v, want %v", commenters, want)
	}
	if c := first.Comments[1]; !c.Hidden || c.HiddenLabel != "hidden: spam" || c.ReviewThreads == nil {
		t.Errorf("eve's comment = %+v, want it hidden as spam", c)
	}
	if second := threads[1]; second.Anchor != "auth/session_test.go:10-14" || !second.Resolved || !second.Folded {
		t.Errorf("second review thread = %+v, want a resolved range, folded", second)
	}
	if daves := got.Entries[3].ReviewThreads; len(daves) != 1 || !daves[0].Outdated || !daves[0].Folded {
		t.Errorf("dave's review threads = %+v, want one outdated, folded", daves)
	}
}
