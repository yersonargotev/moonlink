package desktop_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/yersonargotev/moonlink/internal/desktop"
)

func TestSidebarSaysWhatToDoWhenAProjectCannotBeRead(t *testing.T) {
	offline := &url.Error{Op: "Post", URL: "https://api.github.com/graphql",
		Err: &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "api.github.com"}}}
	limited := http.Header{}
	limited.Set("X-RateLimit-Remaining", "0")
	cases := []struct {
		name    string
		err     error
		kind    string
		message string
		command string
	}{
		{"offline", offline, desktop.ProblemOffline,
			"MoonLink cannot reach github.com. Check your connection, then try again.", ""},
		{"GraphQL rate limit", &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "RATE_LIMITED", Message: "API rate limit exceeded for user ID 1."}}},
			desktop.ProblemRateLimit, "GitHub's rate limit for profile work is used up. Try again in a few minutes.", ""},
		{"REST rate limit", &api.HTTPError{StatusCode: 403, Message: "API rate limit exceeded", Headers: limited},
			desktop.ProblemRateLimit, "GitHub's rate limit for profile work is used up. Try again in a few minutes.", ""},
		{"secondary rate limit", &api.HTTPError{StatusCode: 429, Message: "You have exceeded a secondary rate limit"},
			desktop.ProblemRateLimit, "GitHub's rate limit for profile work is used up. Try again in a few minutes.", ""},
		{"expired token", &api.HTTPError{StatusCode: 401, Message: "Bad credentials"}, desktop.ProblemAuth,
			"The gh login of profile work (alice-acme on github.com) is no longer valid. Log in again, then try again.",
			"gh auth login -h github.com"},
		{"anything else", errors.New("boom"), desktop.ProblemOther, "MoonLink could not read Roadmap (pinned title).", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, _, gh := healthyMachine(t)
			gh.FailBoard("github.com", "tok-acme", "acme", 12, c.err)

			got, err := desktop.New(a).Sidebar(context.Background())
			if err != nil {
				t.Fatal(err)
			}

			p := got.Projects[0]
			want := desktop.Problem{Kind: c.kind, Message: c.message, Command: c.command}
			if p.Problem == nil || *p.Problem != want {
				t.Errorf("Problem = %+v, want %+v", p.Problem, want)
			}
			if p.Error == "" {
				t.Error("Error is empty, want the error itself")
			}
			if got.Projects[1].Problem != nil {
				t.Errorf("alice-labs/3 Problem = %+v, want none", got.Projects[1].Problem)
			}
		})
	}
}

func TestAFailedWriteSaysWhatToDoWhenItCanBeFixed(t *testing.T) {
	offline := &url.Error{Op: "Post", URL: "https://api.github.com/graphql", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}}
	t.Run("expired token", func(t *testing.T) {
		s, gh := loaded(t)
		gh.FailStatusChanges(&api.HTTPError{StatusCode: 401, Message: "Bad credentials"})

		_, err := s.SetStatus(context.Background(), "acme/12", "acme/api#5", "Done")

		want := "could not set acme/api#5 to Done: HTTP 401: Bad credentials. The gh login of profile work (alice-acme on github.com) is no longer valid. Log in again, then try again. Run: gh auth login -h github.com"
		if err == nil || !strings.HasPrefix(err.Error(), "could not set acme/api#5 to Done: ") || !strings.HasSuffix(err.Error(), want[strings.Index(want, ". The gh"):]) {
			t.Errorf("err = %v, want %q", err, want)
		}
	})
	t.Run("offline", func(t *testing.T) {
		s, gh := loaded(t)
		gh.FailMutation("AddComment", offline)

		_, err := s.Comment(context.Background(), project("acme/12"), "acme/api#5", "hello")

		if err == nil || !strings.HasSuffix(err.Error(), ". MoonLink cannot reach github.com. Check your connection, then try again.") {
			t.Errorf("err = %v, want the offline hint", err)
		}
	})
	t.Run("anything else", func(t *testing.T) {
		s, gh := loaded(t)
		gh.FailMutation("AddAssignee", errors.New("boom"))

		_, err := s.Assign(context.Background(), project("acme/12"), "acme/api#5")

		if err == nil || !strings.HasPrefix(err.Error(), "could not assign acme/api#5: ") || !strings.HasSuffix(err.Error(), ": boom") {
			t.Errorf("err = %v, want GitHub's error alone", err)
		}
	})
}
