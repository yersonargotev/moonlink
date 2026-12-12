package setup

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
	"github.com/yersonargotev/moonlink/internal/gh"
)

// SSHResult is what the SSH step set up for a profile. Later steps use it:
// git URL rewrites point at Alias, commit signing uses PublicKeyPath.
type SSHResult struct {
	Alias         string // ssh config Host alias, e.g. github.com-work
	KeyPath       string // private key file
	PublicKeyPath string // KeyPath + ".pub"
	PublicKey     string // "<type> <base64>", without a comment
	Found         SSHFound
	// IdentitiesOnly is whether the reused Host block (FoundNamed,
	// FoundHost) sets "IdentitiesOnly yes".
	IdentitiesOnly bool
	// Unchecked is why the keys on disk were not compared with the
	// account's (FindSSH's rules 2 and 3 were skipped), or nil.
	Unchecked error
}

// SSHFound is how FindSSH found a profile's key and Host alias.
type SSHFound int

const (
	// FoundNone: nothing identifies a key; Alias and KeyPath are MoonLink's
	// own, and the key may not exist yet.
	FoundNone SSHFound = iota
	// FoundNamed: a Host block by MoonLink's naming, <host>-<profile> or one
	// using ~/.ssh/id_ed25519_<profile>.
	FoundNamed
	// FoundHost: a Host block for the profile's host whose key is one of the
	// account's authentication keys.
	FoundHost
	// FoundKey: a key pair in ~/.ssh that is one of the account's
	// authentication keys, with no Host block yet; Alias is MoonLink's.
	FoundKey
)

// keyFound reports whether r names an existing key: one FindSSH found, or
// MoonLink's own key file.
func (r SSHResult) keyFound(sys app.System) bool {
	return r.Found != FoundNone || fileExists(sys, r.KeyPath)
}

// Aliased reports whether r's Host alias already exists in the ssh config.
func (r SSHResult) Aliased() bool { return r.Found == FoundNamed || r.Found == FoundHost }

// Origin says where FindSSH found r's key, or "" for MoonLink's own key.
func (r SSHResult) Origin() string {
	switch r.Found {
	case FoundNamed, FoundHost:
		return "from Host " + r.Alias
	case FoundKey:
		return "an authentication key of the account"
	}
	return ""
}

// AliasIsHost reports whether r's alias is the profile's host itself, so
// git URLs for the host already use r's key and need no rewrite.
func (r SSHResult) AliasIsHost(p config.Profile) bool { return strings.EqualFold(r.Alias, p.Host) }

// SSHAlias is the Host alias MoonLink writes for p: <host>-<profile>.
func SSHAlias(p config.Profile) string { return p.Host + "-" + p.Name }

// SSHKeyPath is where MoonLink generates p's key: ~/.ssh/id_ed25519_<profile>.
func SSHKeyPath(sys app.System, p config.Profile) string {
	return filepath.Join(sys.Home(), ".ssh", "id_ed25519_"+p.Name)
}

// SSHConfigPath is the user's ssh config file, ~/.ssh/config.
func SSHConfigPath(sys app.System) string { return filepath.Join(sys.Home(), ".ssh", "config") }

// SSH makes sure p has an SSH key loaded in the agent (and the macOS
// keychain), uploaded to p's account as both an authentication and a
// signing key, and reachable through a Host alias in ~/.ssh/config. The key
// and alias FindSSH resolves are reused; a found key without a Host block
// gets MoonLink's <host>-<profile> block. When nothing identifies a key,
// the user chooses one of the key pairs in ~/.ssh that no other profile
// (of others) uses, or a new ed25519 key with a passphrase, which is what
// --yes picks. When ResolveSigning finds commits signed with another key,
// the key is uploaded for authentication only. missing are the required
// scopes p's gh account lacks (see Auth); without the key scopes the upload
// is skipped and everything else still runs. account lists the keys of p's
// account.
func SSH(ctx context.Context, s *Session, p config.Profile, others []config.Profile, missing []string, account *AccountKeys) (SSHResult, error) {
	sys := s.App.System
	found, err := FindSSH(ctx, sys, p, account)
	if err != nil {
		return SSHResult{}, err
	}
	if found.Unchecked != nil {
		s.Printf("  ! existing keys: not compared with %s's GitHub keys (%v)\n", p.User, found.Unchecked)
	}

	var refused []string // existing keys GitHub refused as another account's
	for {
		r := found
		chosen := false
		if !r.keyFound(sys) {
			if r, chosen, err = chooseKey(ctx, s, p, others, r, refused); err != nil {
				return SSHResult{}, err
			}
		}
		if err := ensureKey(ctx, s, p, r); err != nil {
			return SSHResult{}, err
		}
		if r.PublicKey, err = ReadPublicKey(sys, r); err != nil {
			return SSHResult{}, err
		}
		if err := ensureAgent(ctx, s, r); err != nil {
			return SSHResult{}, err
		}
		signing, err := ResolveSigning(ctx, sys, p, r, account)
		if err != nil {
			return SSHResult{}, err
		}
		err = ensureUploaded(ctx, s, p, r, account, missing, signing)
		if chosen && err != nil && strings.Contains(err.Error(), "already in use") {
			s.Printf("  ! %s is already an authentication key of another GitHub account; choose another key\n", s.Tilde(r.KeyPath))
			refused = append(refused, r.KeyPath)
			continue
		}
		if err != nil {
			return SSHResult{}, err
		}
		return r, sshConfig(s, p, others, r)
	}
}

// sshConfig writes r's Host block unless it exists. A reused hand-made
// block without "IdentitiesOnly yes" on a host other profiles share can
// sign in as another profile's account (ssh offers the agent's keys first),
// so setup warns and offers to add it; declining keeps only the warning.
func sshConfig(s *Session, p config.Profile, others []config.Profile, r SSHResult) error {
	sys := s.App.System
	if !r.Aliased() {
		block := hostBlockText(sys.Platform(), r.Alias, p.Host, s.Tilde(r.KeyPath))
		if _, err := s.Edit(SSHConfigPath(sys), 0o600, func(old string) (string, error) {
			return insertHostBlock(old, block), nil
		}); err != nil {
			return err
		}
		s.OK("ssh config", "Host "+r.Alias)
		return nil
	}
	s.OK("ssh config", "reusing Host "+r.Alias)
	if !NeedsIdentitiesOnly(p, others, r) {
		return nil
	}
	s.Printf("  ! ssh config: Host %s lacks \"IdentitiesOnly yes\"; other profiles use %s, so ssh may offer one of their keys from the agent and sign in as the wrong account\n", r.Alias, p.Host)
	_, err := s.Edit(SSHConfigPath(sys), 0o600, func(old string) (string, error) {
		return addIdentitiesOnly(old, r.Alias), nil
	})
	if errors.Is(err, ErrDeclined) {
		s.Printf("  - IdentitiesOnly: skipped\n")
		return nil
	}
	return err
}

// NeedsIdentitiesOnly reports whether r reuses a hand-made Host block
// without "IdentitiesOnly yes" while another profile of others uses p's
// host.
func NeedsIdentitiesOnly(p config.Profile, others []config.Profile, r SSHResult) bool {
	return r.Found == FoundHost && !r.IdentitiesOnly && slices.ContainsFunc(others, func(q config.Profile) bool {
		return q.Name != p.Name && strings.EqualFold(q.Host, p.Host)
	})
}

// chooseKey lets the user pick p's key when nothing identifies one: a key
// pair in ~/.ssh that no profile of others uses and GitHub has not refused,
// or a new key at r.KeyPath (the default, and the answer under --yes). With
// no such key pair it asks nothing. chosen reports an existing key.
func chooseKey(ctx context.Context, s *Session, p config.Profile, others []config.Profile, r SSHResult, refused []string) (SSHResult, bool, error) {
	if s.Yes {
		return r, false, nil
	}
	sys := s.App.System
	taken := slices.Clone(refused)
	for _, q := range others {
		if q.Name == p.Name {
			continue
		}
		qr, err := FindSSH(ctx, sys, q, ProfileKeys(sys, s.App.GitHub, q))
		if err == nil && qr.keyFound(sys) {
			taken = append(taken, qr.KeyPath)
		}
	}
	var pairs []keyPair
	var options []string
	for _, k := range keyPairs(sys) {
		if !slices.Contains(taken, k.path) {
			pairs = append(pairs, k)
			options = append(options, s.Tilde(k.path))
		}
	}
	if len(pairs) == 0 {
		return r, false, nil
	}
	options = append(options, "generate a new key at "+s.Tilde(r.KeyPath))
	i, err := s.Choose(fmt.Sprintf("No key in ~/.ssh is on %s's GitHub account yet. Which key should %s use?", p.User, p.Name), options, len(pairs))
	if err != nil || i == len(pairs) {
		return r, false, err
	}
	k := pairs[i]
	return SSHResult{Alias: r.Alias, KeyPath: k.path, PublicKeyPath: k.path + ".pub"}, true, nil
}

// namedBlock finds p's Host block by MoonLink's naming: named
// <host>-<profile>, or for p's host using p's key file.
func namedBlock(sys app.System, blocks []sshHostBlock, p config.Profile) (SSHResult, bool, error) {
	alias, keyPath := SSHAlias(p), SSHKeyPath(sys, p)
	for _, b := range blocks {
		named := b.hasPattern(alias)
		if named && !strings.EqualFold(b.hostName(), p.Host) {
			return SSHResult{}, false, fmt.Errorf("ssh config already has Host %s pointing to %s, not %s; fix or remove that block", alias, b.hostName(), p.Host)
		}
		if !strings.EqualFold(b.hostName(), p.Host) {
			continue
		}
		var files []string
		for _, f := range b.identityFiles {
			files = append(files, untilde(sys, f))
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
			if _, err := sys.ReadFile(f); err == nil {
				return SSHResult{Alias: b.alias(), KeyPath: f, PublicKeyPath: f + ".pub", Found: FoundNamed, IdentitiesOnly: b.identitiesOnly}, true, nil
			}
		}
		return SSHResult{}, false, fmt.Errorf("ssh config Host %s uses %s, which does not exist; restore the key or remove the block", b.alias(), Tilde(sys, files[0]))
	}
	return SSHResult{}, false, nil
}

// ensureKey generates p's key unless r's key exists. A generated key must
// have a passphrase; an existing one without is reused with a warning.
func ensureKey(ctx context.Context, s *Session, p config.Profile, r SSHResult) error {
	sys := s.App.System
	keyPath := r.KeyPath
	if _, err := sys.ReadFile(keyPath); err == nil {
		detail := s.Tilde(keyPath)
		if o := r.Origin(); o != "" {
			detail += " (" + o + ")"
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

// ensureUploaded uploads the key with `gh ssh-key add` for each use signing
// needs (see SigningResult.Uploads) that is missing on p's account. gh acts
// on the token in its environment, so the upload goes to p's account even
// when another account is active. It is skipped, saying so, while missing
// includes a scope the upload needs.
func ensureUploaded(ctx context.Context, s *Session, p config.Profile, r SSHResult, account *AccountKeys, missing []string, signing SigningResult) error {
	var blocking []string
	for _, scope := range gh.GitScopes {
		if slices.Contains(missing, scope) {
			blocking = append(blocking, scope)
		}
	}
	if len(blocking) > 0 {
		s.Printf("  - GitHub keys: skipped until gh has %s; run the commands above, then re-run moonlink setup\n", strings.Join(blocking, ", "))
		return nil
	}
	auth, err := account.Auth(ctx)
	if err != nil {
		return err
	}
	uses := signing.Uploads(r.PublicKey)
	keys, err := account.Uploads(ctx, uses)
	if err != nil {
		return fmt.Errorf("list SSH keys of %s on %s: %w", p.User, p.Host, err)
	}
	env := gh.Env(p.Host, auth.Token)
	missingUses := MissingUploads(keys, r.PublicKey, uses)
	for _, typ := range keyUses {
		what := fmt.Sprintf("GitHub %s key", typ)
		if typ == app.SSHKeySigning && signing.SignsWithOtherKey(r.PublicKey) {
			s.OK(what, "not needed, commits are signed with "+signing.KeyName)
			continue
		}
		if !slices.Contains(missingUses, typ) {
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

// keyUses are what GitHub must have p's key for.
var keyUses = []app.SSHKeyType{app.SSHKeyAuthentication, app.SSHKeySigning}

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
