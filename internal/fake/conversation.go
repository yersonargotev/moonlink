package fake

import (
	"context"
	"fmt"

	"github.com/yersonargotev/moonlink/internal/app"
)

type convKey struct {
	host, token, repo string
	number            int
}

// SetConversation scripts the conversation of repo#number as seen by token
// on host, replacing any scripted before. Unscripted conversations fail as
// not found.
func (g *GitHub) SetConversation(host, token, repo string, number int, c app.Conversation) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.convs[convKey{host, token, repo, number}] = c
}

// Conversation returns the scripted conversation. It waits for
// HoldMutation("Conversation ...") holds and fails after
// FailMutation("Conversation", err), without being recorded as a mutation.
func (g *GitHub) Conversation(_ context.Context, auth app.Auth, repo string, number int) (app.Conversation, error) {
	g.awaitHolds(fmt.Sprintf("Conversation %s#%d", repo, number))
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.failures["Conversation"]; err != nil {
		return app.Conversation{}, err
	}
	c, ok := g.convs[convKey{auth.Host, auth.Token, repo, number}]
	if !ok {
		return app.Conversation{}, fmt.Errorf("fake: %s#%d not found on %s for this token", repo, number, auth.Host)
	}
	return c, nil
}
