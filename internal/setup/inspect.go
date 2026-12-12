package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

// Read-only inspection of what the setup steps would change, shared by the
// steps themselves and by doctor.

// FindSSH resolves which key and Host alias p uses, trying in order:
//
//  1. a ~/.ssh/config block by MoonLink's naming (FoundNamed);
//  2. a block for p's host whose key is one of the authentication keys of
//     p's account (FoundHost), preferring a real alias over the bare host
//     block, then file order;
//  3. a key pair in ~/.ssh that is one of those keys (FoundKey);
//  4. otherwise MoonLink's own alias and key path (FoundNone); the key may
//     not exist yet.
//
// GitHub accepts a key for authentication on one account only, so rules 2
// and 3 identify p's key unambiguously. They list account's authentication
// keys only when ~/.ssh holds a candidate; when that listing fails they are
// skipped and Unchecked says why. Setup and doctor share this resolution.
func FindSSH(ctx context.Context, sys app.System, p config.Profile, account *AccountKeys) (SSHResult, error) {
	data, err := sys.ReadFile(SSHConfigPath(sys))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return SSHResult{}, err
	}
	blocks := parseSSHConfig(string(data))
	if r, ok, err := namedBlock(sys, blocks, p); err != nil || ok {
		return r, err
	}
	own := SSHKeyPath(sys, p)
	r := SSHResult{Alias: SSHAlias(p), KeyPath: own, PublicKeyPath: own + ".pub"}

	type hostKey struct {
		block sshHostBlock
		key   keyPair
	}
	var hostKeys []hostKey
	for _, b := range blocks {
		if !strings.EqualFold(b.hostName(), p.Host) {
			continue
		}
		for _, f := range b.identityFiles {
			if k, ok := readKeyPair(sys, untilde(sys, f)); ok {
				hostKeys = append(hostKeys, hostKey{b, k})
			}
		}
	}
	pairs := keyPairs(sys)
	if len(hostKeys) == 0 && len(pairs) == 0 {
		return r, nil
	}
	keys, err := account.List(ctx, app.SSHKeyAuthentication)
	if err != nil {
		r.Unchecked = err
		return r, nil
	}
	onAccount := func(k keyPair) bool { return hasKey(keys, k.pub, app.SSHKeyAuthentication) }

	var bare *hostKey
	for _, hk := range hostKeys {
		if !onAccount(hk.key) {
			continue
		}
		if strings.EqualFold(hk.block.alias(), p.Host) {
			if bare == nil {
				bare = &hk
			}
			continue
		}
		return hk.key.result(hk.block.alias(), FoundHost, hk.block.identitiesOnly), nil
	}
	if bare != nil {
		return bare.key.result(bare.block.alias(), FoundHost, bare.block.identitiesOnly), nil
	}
	for _, k := range pairs {
		if onAccount(k) {
			return k.result(SSHAlias(p), FoundKey, false), nil
		}
	}
	return r, nil
}

// keyPair is a private key file whose public half sits beside it.
type keyPair struct {
	path string // private key
	pub  string // "<type> <base64>"
}

// result is the SSHResult using k behind alias.
func (k keyPair) result(alias string, found SSHFound, identitiesOnly bool) SSHResult {
	return SSHResult{Alias: alias, KeyPath: k.path, PublicKeyPath: k.path + ".pub", PublicKey: k.pub, Found: found, IdentitiesOnly: identitiesOnly}
}

// readKeyPair reads the key pair of the private key at path; ok is false
// unless both halves are readable and the public one parses.
func readKeyPair(sys app.System, path string) (keyPair, bool) {
	if !fileExists(sys, path) {
		return keyPair{}, false
	}
	data, err := sys.ReadFile(path + ".pub")
	if err != nil {
		return keyPair{}, false
	}
	pub, err := normalizeKey(string(data))
	if err != nil {
		return keyPair{}, false
	}
	return keyPair{path: path, pub: pub}, true
}

// keyPairs are the key pairs in ~/.ssh, by file name: each <name>.pub whose
// private <name> exists, skipping authorized_keys, known_hosts files, and
// anything unreadable. Include files of the ssh config are not followed.
func keyPairs(sys app.System) []keyPair {
	dir := filepath.Join(sys.Home(), ".ssh")
	entries, err := sys.ReadDir(dir)
	if err != nil {
		return nil
	}
	var pairs []keyPair
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".pub")
		if !ok || e.IsDir() || strings.HasPrefix(name, "authorized_keys") || strings.HasPrefix(name, "known_hosts") {
			continue
		}
		if k, ok := readKeyPair(sys, filepath.Join(dir, name)); ok {
			pairs = append(pairs, k)
		}
	}
	return pairs
}

// ReadPublicKey reads r's public key as "<type> <base64>".
func ReadPublicKey(sys app.System, r SSHResult) (string, error) {
	data, err := sys.ReadFile(r.PublicKeyPath)
	if err != nil {
		return "", fmt.Errorf("read public key: %w (recreate it with: ssh-keygen -y -f %s)", err, r.KeyPath)
	}
	pub, err := normalizeKey(string(data))
	if err != nil {
		return "", fmt.Errorf("%s: %w", Tilde(sys, r.PublicKeyPath), err)
	}
	return pub, nil
}

// MissingUploads are the uses (authentication, signing) GitHub does not
// have public key pub for, among an account's keys.
func MissingUploads(keys []app.SSHKey, pub string) []app.SSHKeyType {
	var missing []app.SSHKeyType
	for _, typ := range keyUses {
		if !hasKey(keys, pub, typ) {
			missing = append(missing, typ)
		}
	}
	return missing
}

// RewritePrefixes are the git URL prefixes Rewrites routes through alias
// for p's owners, and those the global git config does not rewrite yet. A
// prefix the user already rewrites elsewhere counts as rewritten, as in
// Rewrites. Both are empty when alias is p's host: no rewrite is needed.
func RewritePrefixes(sys app.System, p config.Profile, alias string) (all, missing []string, err error) {
	cfg, err := readGitConfig(sys)
	if err != nil {
		return nil, nil, err
	}
	for _, ru := range rewrites(p, alias) {
		all = append(all, ru.from)
		if _, ok := cfg.rewriteOf(ru.from); !ok {
			missing = append(missing, ru.from)
		}
	}
	return all, missing, nil
}

// SigningConfigured reports whether Signing has nothing left to do for p
// with key r: the signing file is as setup writes it and the global git
// config includes it for every remote of p.
func SigningConfigured(sys app.System, p config.Profile, r SSHResult) (bool, error) {
	sg := signingFor(sys, p, r)
	data, err := sys.ReadFile(sg.file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	cfg, err := readGitConfig(sys)
	if err != nil {
		return false, err
	}
	return string(data) == sg.content && len(sg.missingIncludes(cfg)) == 0, nil
}

func readGitConfig(sys app.System) (gitConfig, error) {
	data, err := sys.ReadFile(GitConfigPath(sys))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return parseGitConfig(string(data)), nil
}
