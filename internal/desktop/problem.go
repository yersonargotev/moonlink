package desktop

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/yersonargotev/moonlink/internal/config"
)

// The kinds of Problem.
const (
	ProblemOffline   = "offline"    // GitHub could not be reached
	ProblemRateLimit = "rate-limit" // GitHub's rate limit is used up
	ProblemAuth      = "auth"       // GitHub refused the profile's gh token
	ProblemOther     = "other"
)

// Problem is why a pinned project could not be read, said so that a
// person knows what to do; the error itself stays in PinnedProject.Error.
type Problem struct {
	Kind    string `json:"kind"`    // one of the Problem* constants
	Message string `json:"message"` // what happened and what to do
	// Command is what to run in a terminal to fix it, if anything: for
	// ProblemAuth, the gh login of the profile's host.
	Command string `json:"command,omitempty"`
}

// problemOf sorts err, which reading project title as profile prof
// returned, into a Problem.
func problemOf(err error, title string, prof config.Profile) *Problem {
	if p := actionable(err, prof); p != nil {
		return p
	}
	return &Problem{Kind: ProblemOther, Message: fmt.Sprintf("MoonLink could not read %s.", title)}
}

// hinted is err, which a write as profile prof returned, followed by what
// to do about it when the person can act on it: offline, rate-limited, or
// logged out (see actionable). Any other error is returned as it is.
func hinted(err error, prof config.Profile) error {
	p := actionable(err, prof)
	if p == nil {
		return err
	}
	hint := p.Message
	if p.Command != "" {
		hint += " Run: " + p.Command
	}
	return fmt.Errorf("%w. %s", err, hint)
}

// actionable sorts err, which a call to GitHub as profile prof returned,
// into a Problem the person can act on, or nil.
func actionable(err error, prof config.Profile) *Problem {
	host := prof.Host
	if host == "" {
		host = "github.com"
	}
	switch {
	case unauthorized(err):
		return &Problem{Kind: ProblemAuth,
			Message: fmt.Sprintf("The gh login of profile %s (%s on %s) is no longer valid. Log in again, then try again.", prof.Name, prof.User, host),
			Command: "gh auth login -h " + host}
	case rateLimited(err):
		return &Problem{Kind: ProblemRateLimit,
			Message: fmt.Sprintf("GitHub's rate limit for profile %s is used up. Try again in a few minutes.", prof.Name)}
	case unreachable(err):
		return &Problem{Kind: ProblemOffline,
			Message: fmt.Sprintf("MoonLink cannot reach %s. Check your connection, then try again.", host)}
	}
	return nil
}

// unauthorized is GitHub refusing the token: expired or revoked.
func unauthorized(err error) bool {
	var h *api.HTTPError
	return errors.As(err, &h) && h.StatusCode == 401
}

// rateLimited is GitHub's primary or secondary rate limit: a GraphQL
// RATE_LIMITED error, a 429, or a 403 with no requests left or about a
// rate limit.
func rateLimited(err error) bool {
	var g *api.GraphQLError
	if errors.As(err, &g) {
		for _, e := range g.Errors {
			if e.Type == "RATE_LIMITED" {
				return true
			}
		}
	}
	var h *api.HTTPError
	if !errors.As(err, &h) {
		return false
	}
	return h.StatusCode == 429 || h.StatusCode == 403 &&
		(h.Headers.Get("X-RateLimit-Remaining") == "0" || strings.Contains(strings.ToLower(h.Message), "rate limit"))
}

// unreachable is a request that got no response: no network, DNS, a
// refused connection, or a timeout.
func unreachable(err error) bool {
	var u *url.Error
	var op *net.OpError
	var dns *net.DNSError
	return errors.As(err, &u) || errors.As(err, &op) || errors.As(err, &dns)
}
