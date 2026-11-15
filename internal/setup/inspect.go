package setup

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

// Read-only inspection of what the setup steps would change, shared by the
// steps themselves and by doctor.

// FindSSH reads which alias and key p uses: an existing ~/.ssh/config block
// for p's host named <host>-<profile> or using p's key file (aliased is
// true), else the alias and key path SSH would create. The key may not
// exist yet.
func FindSSH(sys app.System, p config.Profile) (r SSHResult, aliased bool, err error) {
	data, err := sys.ReadFile(SSHConfigPath(sys))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return SSHResult{}, false, err
	}
	return findAlias(sys, string(data), p)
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
// Rewrites.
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
