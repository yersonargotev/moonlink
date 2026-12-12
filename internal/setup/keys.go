package setup

import (
	"context"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

// AccountKeys lists the SSH keys of one GitHub account, each use at most
// once, so finding a profile's key and checking its upload share one
// listing. The account's Auth is also resolved at most once, and only when
// a listing needs it.
type AccountKeys struct {
	github  app.GitHub
	resolve func(context.Context) (app.Auth, error)

	auth    *app.Auth
	authErr error
	lists   map[app.SSHKeyType]keyList
}

// keyList is one listing of an account's keys, or why it failed.
type keyList struct {
	keys []app.SSHKey
	err  error
}

// NewAccountKeys lists keys through g as the account resolve returns.
func NewAccountKeys(g app.GitHub, resolve func(context.Context) (app.Auth, error)) *AccountKeys {
	return &AccountKeys{github: g, resolve: resolve, lists: map[app.SSHKeyType]keyList{}}
}

// ProfileKeys lists the keys of p's account with the token gh has for it.
func ProfileKeys(sys app.System, g app.GitHub, p config.Profile) *AccountKeys {
	return NewAccountKeys(g, func(ctx context.Context) (app.Auth, error) {
		token, err := gh.Token(ctx, sys, p.Host, p.User)
		return app.Auth{Host: p.Host, Token: token}, err
	})
}

// Auth is the account the keys are listed as.
func (k *AccountKeys) Auth(ctx context.Context) (app.Auth, error) {
	if k.auth == nil && k.authErr == nil {
		a, err := k.resolve(ctx)
		if err != nil {
			k.authErr = err
		} else {
			k.auth = &a
		}
	}
	if k.authErr != nil {
		return app.Auth{}, k.authErr
	}
	return *k.auth, nil
}

// List is the account's keys for use.
func (k *AccountKeys) List(ctx context.Context, use app.SSHKeyType) ([]app.SSHKey, error) {
	if l, ok := k.lists[use]; ok {
		return l.keys, l.err
	}
	var l keyList
	if auth, err := k.Auth(ctx); err != nil {
		l.err = err
	} else {
		l.keys, l.err = k.github.SSHKeys(ctx, auth, use)
	}
	k.lists[use] = l
	return l.keys, l.err
}

// Uploads lists the account's keys for every use MoonLink uploads a key
// for, as MissingUploads takes them.
func (k *AccountKeys) Uploads(ctx context.Context) ([]app.SSHKey, error) {
	var keys []app.SSHKey
	for _, use := range keyUses {
		l, err := k.List(ctx, use)
		if err != nil {
			return nil, err
		}
		keys = append(keys, l...)
	}
	return keys, nil
}
