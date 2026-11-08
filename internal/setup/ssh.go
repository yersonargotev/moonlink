package setup

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/moonlink-cli/moonlink/internal/app"
	"github.com/moonlink-cli/moonlink/internal/config"
	"github.com/moonlink-cli/moonlink/internal/gh"
)

// SSHResult is what the SSH step set up for a profile. Later steps use it:
// git URL rewrites point at Alias, commit signing uses PublicKeyPath.
type SSHResult struct {
	Alias         string // ssh config Host alias, e.g. github.com-work
	KeyPath       string // private key file
	PublicKeyPath string // KeyPath + ".pub"
	PublicKey     string // "<type> <base64>", without a comment
}

// SSHAlias is the Host alias MoonLink writes for p: <host>-<profile>.
func SSHAlias(p config.Profile) string { return p.Host + "-" + p.Name }

// SSHKeyPath is where MoonLink generates p's key: ~/.ssh/id_ed25519_<profile>.
func SSHKeyPath(sys app.System, p config.Profile) string {
	return filepath.Join(sys.Home(), ".ssh", "id_ed25519_"+p.Name)
}

// SSHConfigPath is the user's ssh config file, ~/.ssh/config.
func SSHConfigPath(sys app.System) string { return filepath.Join(sys.Home(), ".ssh", "config") }

// SSH makes sure p has an ed25519 key with a passphrase, loaded in the
// agent (and the macOS keychain), uploaded to p's account as both an
// authentication and a signing key, and reachable through a Host alias in
// ~/.ssh/config. An alias that already points to p's host with an existing
// key (named <host>-<profile>, or using p's key file) is reused as is.
// missing are the required scopes p's gh account lacks (see Auth); without
// the key scopes the upload is skipped and everything else still runs.
func SSH(ctx context.Context, s *Session, p config.Profile, missing []string) (SSHResult, error) {
	sys := s.App.System
	cfgPath := SSHConfigPath(sys)
	data, err := sys.ReadFile(cfgPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return SSHResult{}, err
	}
	r, existing, err := findAlias(s, string(data), p)
	if err != nil {
		return SSHResult{}, err
	}

	if err := ensureKey(ctx, s, p, r.KeyPath, existing); err != nil {
		return SSHResult{}, err
	}
	pubData, err := sys.ReadFile(r.PublicKeyPath)
	if err != nil {
		return SSHResult{}, fmt.Errorf("read public key: %w (recreate it with: ssh-keygen -y -f %s)", err, r.KeyPath)
	}
	r.PublicKey, err = normalizeKey(string(pubData))
	if err != nil {
		return SSHResult{}, fmt.Errorf("%s: %w", s.Tilde(r.PublicKeyPath), err)
	}
	if err := ensureAgent(ctx, s, r); err != nil {
		return SSHResult{}, err
	}
	if err := ensureUploaded(ctx, s, p, r, missing); err != nil {
		return SSHResult{}, err
	}

	if existing {
		s.OK("ssh config", "reusing Host "+r.Alias)
		return r, nil
	}
	block := hostBlockText(sys.Platform(), r.Alias, p.Host, s.Tilde(r.KeyPath))
	if _, err := s.Edit(cfgPath, 0o600, func(old string) (string, error) {
		return insertHostBlock(old, block), nil
	}); err != nil {
		return SSHResult{}, err
	}
	s.OK("ssh config", "Host "+r.Alias)
	return r, nil
}

// findAlias picks the alias and key for p, reusing a matching ssh config
// block when there is one.
func findAlias(s *Session, cfg string, p config.Profile) (SSHResult, bool, error) {
	alias, keyPath := SSHAlias(p), SSHKeyPath(s.App.System, p)
	for _, b := range parseSSHConfig(cfg) {
		named := b.hasPattern(alias)
		if named && !strings.EqualFold(b.hostName(), p.Host) {
			return SSHResult{}, false, fmt.Errorf("ssh config already has Host %s pointing to %s, not %s; fix or remove that block", alias, b.hostName(), p.Host)
		}
		if !strings.EqualFold(b.hostName(), p.Host) {
			continue
		}
		var files []string
		for _, f := range b.identityFiles {
			files = append(files, s.Untilde(f))
		}
		usesKey := false
		for _, f := range files {
			usesKey = usesKey || f == keyPath
		}
		if !named && !usesKey {
			continue
		}
		if len(files) == 0 {
			return SSHResult{}, false, fmt.Errorf("ssh config Host %s has no IdentityFile; add one or remove the block", alias)
		}
		for _, f := range files {
			if _, err := s.App.System.ReadFile(f); err == nil {
				return SSHResult{Alias: b.alias(), KeyPath: f, PublicKeyPath: f + ".pub"}, true, nil
			}
		}
		return SSHResult{}, false, fmt.Errorf("ssh config Host %s uses %s, which does not exist; restore the key or remove the block", b.alias(), s.Tilde(files[0]))
	}
	return SSHResult{Alias: alias, KeyPath: keyPath, PublicKeyPath: keyPath + ".pub"}, false, nil
}

// ensureKey generates p's key unless keyPath exists. A generated key must
// have a passphrase; an existing one without is reused with a warning.
func ensureKey(ctx context.Context, s *Session, p config.Profile, keyPath string, reused bool) error {
	sys := s.App.System
	if _, err := sys.ReadFile(keyPath); err == nil {
		detail := s.Tilde(keyPath)
		if reused {
			detail += " (from ssh config)"
		}
		if !HasPassphrase(ctx, sys, keyPath) {
			s.Printf("  ! key: %s has no passphrase; add one with: ssh-keygen -p -f %s\n", detail, keyPath)
			return nil
		}
		s.OK("key", detail)
		return nil
	}
	if err := sys.MkdirAll(filepath.Dir(keyPath), 0o700); err != nil {
		return err
	}
	_, err := s.Do(ctx, fmt.Sprintf("generate ed25519 key %s (enter a passphrase when asked)", s.Tilde(keyPath)), app.Command{
		Name:        "ssh-keygen",
		Args:        []string{"-t", "ed25519", "-C", p.User + "@" + p.Host, "-f", keyPath},
		Interactive: true,
	})
	if err != nil {
		return err
	}
	if !HasPassphrase(ctx, sys, keyPath) {
		return fmt.Errorf("the new key %s has no passphrase; add one with `ssh-keygen -p -f %s` (or delete the key pair) and re-run moonlink setup", s.Tilde(keyPath), keyPath)
	}
	s.OK("key", s.Tilde(keyPath))
	return nil
}

// HasPassphrase reports whether the private key at keyPath is protected:
// ssh-keygen cannot read it with an empty passphrase.
func HasPassphrase(ctx context.Context, sys app.System, keyPath string) bool {
	_, err := sys.Exec(ctx, app.Command{Name: "ssh-keygen", Args: []string{"-y", "-P", "", "-f", keyPath}})
	return err != nil
}

// ensureAgent loads the key into the agent unless `ssh-add -l` already
// lists its fingerprint. Per OS: macOS also stores the passphrase in the
// keychain; Linux uses the running ssh-agent; Windows uses the OpenSSH
// Authentication Agent service.
func ensureAgent(ctx context.Context, s *Session, r SSHResult) error {
	fp, err := fingerprint(r.PublicKey)
	if err != nil {
		return err
	}
	listed, _ := s.App.System.Exec(ctx, app.Command{Name: "ssh-add", Args: []string{"-l"}}) // exits non-zero when the agent is empty
	if strings.Contains(string(listed), fp) {
		s.OK("agent", "key loaded")
		return nil
	}
	c := app.Command{Name: "ssh-add", Args: []string{r.KeyPath}, Interactive: true}
	what := "add the key to the ssh agent"
	var hint string
	switch s.App.System.Platform() {
	case "darwin":
		c.Args = []string{"--apple-use-keychain", r.KeyPath}
		what = "add the key to the ssh agent and the macOS keychain"
	case "windows":
		hint = "start the OpenSSH agent from an admin PowerShell: Get-Service ssh-agent | Set-Service -StartupType Automatic; Start-Service ssh-agent"
	default:
		hint = `start an agent first: eval "$(ssh-agent -s)"`
	}
	if _, err := s.Do(ctx, what, c); err != nil {
		if hint != "" && !errors.Is(err, ErrDeclined) {
			return fmt.Errorf("%w\n%s", err, hint)
		}
		return err
	}
	s.OK("agent", "key loaded")
	return nil
}

// ensureUploaded uploads the key with `gh ssh-key add` for each use it is
// missing on p's account. gh acts on the token in its environment, so the
// upload goes to p's account even when another account is active. It is
// skipped, saying so, while missing includes a scope the upload needs.
func ensureUploaded(ctx context.Context, s *Session, p config.Profile, r SSHResult, missing []string) error {
	var blocking []string
	for _, scope := range []string{"admin:public_key", "admin:ssh_signing_key"} {
		if slices.Contains(missing, scope) {
			blocking = append(blocking, scope)
		}
	}
	if len(blocking) > 0 {
		s.Printf("  - GitHub keys: skipped until gh has %s; run the commands above, then re-run moonlink setup\n", strings.Join(blocking, ", "))
		return nil
	}
	token, err := gh.Token(ctx, s.App.System, p.Host, p.User)
	if err != nil {
		return err
	}
	keys, err := s.App.GitHub.SSHKeys(ctx, app.Auth{Host: p.Host, Token: token})
	if err != nil {
		return fmt.Errorf("list SSH keys of %s on %s: %w", p.User, p.Host, err)
	}
	env := []string{"GH_HOST=" + p.Host, "GH_TOKEN=" + token}
	if p.Host != config.DefaultHost {
		env[1] = "GH_ENTERPRISE_TOKEN=" + token
	}
	for _, typ := range []app.SSHKeyType{app.SSHKeyAuthentication, app.SSHKeySigning} {
		what := fmt.Sprintf("GitHub %s key", typ)
		if hasKey(keys, r.PublicKey, typ) {
			s.OK(what, "uploaded")
			continue
		}
		_, err := s.Do(ctx, fmt.Sprintf("upload the key to %s on %s for %s", p.User, p.Host, typ), app.Command{
			Name: "gh",
			Args: []string{"ssh-key", "add", r.PublicKeyPath, "--title", "moonlink-" + p.Name, "--type", string(typ)},
			Env:  env,
		})
		if err != nil {
			return err
		}
		s.OK(what, "uploaded")
	}
	return nil
}

func hasKey(keys []app.SSHKey, pub string, typ app.SSHKeyType) bool {
	for _, k := range keys {
		if k.Type != typ {
			continue
		}
		if n, err := normalizeKey(k.Key); err == nil && n == pub {
			return true
		}
	}
	return false
}

// normalizeKey drops the comment of an authorized_keys-style public key.
func normalizeKey(line string) (string, error) {
	f := strings.Fields(line)
	if len(f) < 2 {
		return "", errors.New("not an SSH public key")
	}
	return f[0] + " " + f[1], nil
}

// fingerprint is the SHA256 fingerprint ssh-add -l and ssh-keygen -l print.
func fingerprint(pub string) (string, error) {
	f := strings.Fields(pub)
	blob, err := base64.StdEncoding.DecodeString(f[len(f)-1])
	if err != nil {
		return "", fmt.Errorf("decode public key: %w", err)
	}
	sum := sha256.Sum256(blob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), nil
}
