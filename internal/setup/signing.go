package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
	"github.com/yersonargotev/moonlink/internal/config"
)

// SigningFound is which of ResolveSigning's rules found a profile's commit
// signing.
type SigningFound int

const (
	// SigningNone: no SSH signing applies to the profile's repositories, or
	// a hand-made one could not be compared with the account's signing keys
	// (Unchecked says why).
	SigningNone SigningFound = iota
	// SigningOwn: MoonLink's own signing file, included for every remote of
	// the profile.
	SigningOwn
	// SigningReused: SSH signing made without MoonLink whose key is one of
	// the account's signing keys.
	SigningReused
	// SigningUnverified: SSH signing made without MoonLink whose key is not
	// one of the account's signing keys, or cannot be resolved.
	SigningUnverified
)

// SigningResult is how git signs the commits of a profile's repositories.
type SigningResult struct {
	Found SigningFound
	// Key is the public key commits are signed with, "<type> <base64>",
	// when Found is SigningReused.
	Key string
	// KeyName shows Key: its file as ~/..., or a literal key's type and
	// fingerprint.
	KeyName string
	// Detail describes the result for doctor and setup.
	Detail string
	// Unchecked is why a hand-made signing setup was not compared with the
	// account's signing keys, or nil.
	Unchecked error
}

// OK reports whether commits of the profile's repositories show as
// Verified: MoonLink's signing, or a reused one.
func (g SigningResult) OK() bool { return g.Found == SigningOwn || g.Found == SigningReused }

// SignsWithOtherKey reports whether commits are signed with a reused key
// other than the profile's SSH key pub, which then needs no signing upload.
func (g SigningResult) SignsWithOtherKey(pub string) bool {
	return g.Found == SigningReused && g.Key != pub
}

// Uploads are the uses GitHub must have the profile's SSH key pub for:
// authentication, and signing unless commits are signed with another key.
func (g SigningResult) Uploads(pub string) []app.SSHKeyType {
	if g.SignsWithOtherKey(pub) {
		return []app.SSHKeyType{app.SSHKeyAuthentication}
	}
	return keyUses
}

// ResolveSigning finds the SSH commit signing git applies to p's
// repositories, whose SSH key is r, by these rules:
//
//  1. MoonLink's own signing file, as Signing writes it and included for
//     every remote of p (SigningOwn);
//  2. otherwise, the signing the global git config sets for p's remotes:
//     gpg.format ssh, commit.gpgsign true, and a user.signingkey that is
//     one of the account's signing keys (SigningReused), or is not or
//     cannot be resolved (SigningUnverified);
//  3. otherwise none (SigningNone).
//
// Rule 2 follows include and includeIf as git does, later values winning.
// An includeIf "hasconfig:remote.*.url:…" applies when its pattern matches
// one of p's remote URLs; an includeIf "gitdir:…" cannot be tied to
// remotes, so it applies only when the key it sets is one of the account's
// signing keys; other conditions never apply. Repository config and
// $GIT_CONFIG_* are not read, and nothing is run. The account's signing
// keys are listed only when the config sets SSH signing; when that listing
// fails, rule 2 is skipped and Unchecked says why. Setup and doctor share
// this resolution.
func ResolveSigning(ctx context.Context, sys app.System, p config.Profile, r SSHResult, account *AccountKeys) (SigningResult, error) {
	sg := signingFor(sys, p, r)
	written, missing, err := ownSigning(sys, sg)
	if err != nil {
		return SigningResult{}, err
	}
	if written && len(missing) == 0 {
		return SigningResult{Found: SigningOwn, Detail: "SSH key " + Tilde(sys, r.PublicKeyPath)}, nil
	}
	notSetUp := SigningResult{Detail: "SSH commit signing is not set up for " + p.Name + "'s repositories"}
	if written {
		quoted := make([]string, len(missing))
		for i, c := range missing {
			quoted[i] = gitSubsection(c)
		}
		notSetUp.Detail += ": " + Tilde(sys, sg.file) + " is not included for " + strings.Join(quoted, ", ")
	}
	entries, err := loadGitConfig(sys, sg.file)
	if err != nil {
		return SigningResult{}, err
	}
	ev := signingEval{sys: sys, entries: entries, urls: remoteURLs(p, r)}
	if !ev.effective(everyGitdir).signs() && !ev.effective(noGitdir).signs() {
		return notSetUp, nil
	}
	keys, err := account.List(ctx, app.SSHKeySigning)
	if err != nil {
		notSetUp.Detail += "; SSH signing in the git config not compared with " + p.User + "'s signing keys: " + err.Error()
		notSetUp.Unchecked = err
		return notSetUp, nil
	}
	onAccount := func(e *configEntry) bool {
		k, err := readSigningKey(sys, e.value)
		return err == nil && hasKey(keys, k.pub, app.SSHKeySigning)
	}
	eff := ev.effective(func(inc *gitInclude) bool {
		key := ev.lastKey(inc)
		return key != nil && onAccount(key)
	})
	if !eff.signs() {
		return notSetUp, nil
	}
	if eff.key == nil {
		return SigningResult{Found: SigningUnverified, Detail: fmt.Sprintf(
			"gpg.format is ssh and commit.gpgsign is true (from %s) but user.signingkey is not set, so git signs with the ssh agent's first key, which cannot be checked",
			ev.source(eff.gpgsign))}, nil
	}
	src := ev.source(eff.key)
	k, err := readSigningKey(sys, eff.key.value)
	if err != nil {
		return SigningResult{Found: SigningUnverified, Detail: fmt.Sprintf("user.signingkey %s (from %s) %v", eff.key.value, src, err)}, nil
	}
	if !hasKey(keys, k.pub, app.SSHKeySigning) {
		return SigningResult{Found: SigningUnverified, KeyName: k.name, Detail: fmt.Sprintf(
			"%s (from %s) is not a signing key of %s; commits show as Unverified", k.name, src, p.User)}, nil
	}
	return SigningResult{Found: SigningReused, Key: k.pub, KeyName: k.name, Detail: "SSH key " + k.name + ", from " + src}, nil
}

// ownSigning reports whether sg's signing file is as setup writes it, and
// the conditions the global git config does not include it for yet. Signing
// has nothing left to write when the file is written and none is missing.
func ownSigning(sys app.System, sg signing) (written bool, missing []string, err error) {
	data, err := sys.ReadFile(sg.file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	cfg, err := readGitConfig(sys)
	if err != nil {
		return false, nil, err
	}
	return string(data) == sg.content, sg.missingIncludes(cfg), nil
}

// remoteURLs are sample remote URLs of p's repositories, one per form
// signingFor includes MoonLink's signing for: through r's alias, and by SSH
// and HTTPS on p's host, for each owner.
func remoteURLs(p config.Profile, r SSHResult) []string {
	var urls []string
	for _, owner := range p.Owners() {
		if !r.AliasIsHost(p) {
			urls = append(urls, "git@"+r.Alias+":"+owner+"/repo.git")
		}
		urls = append(urls, "git@"+p.Host+":"+owner+"/repo.git", "https://"+p.Host+"/"+owner+"/repo.git")
	}
	return urls
}

// gitInclude is an include or includeIf directive that was followed.
type gitInclude struct {
	condition string // the includeIf condition; "" for include.path
	file      string // the included file
}

// everyGitdir and noGitdir decide every gitdir include the same way.
func everyGitdir(*gitInclude) bool { return true }
func noGitdir(*gitInclude) bool    { return false }

// byDirectory reports whether inc's condition is on the repository's
// directory (gitdir: or gitdir/i:).
func (inc *gitInclude) byDirectory() bool {
	return strings.HasPrefix(inc.condition, "gitdir:") || strings.HasPrefix(inc.condition, "gitdir/i:")
}

// configEntry is an entry of the global git config with includes expanded:
// the file it is in, and the includes that brought it in, outermost first.
type configEntry struct {
	gitEntry
	file string
	via  []*gitInclude
}

// maxIncludeDepth is how deep git follows nested includes.
const maxIncludeDepth = 10

// loadGitConfig reads the global git config with its includes expanded in
// place, as git reads it. An include whose file cannot be read is skipped,
// as git does, and includes nested deeper than maxIncludeDepth are not
// followed. Entries own brings in, MoonLink's signing file for the profile,
// are left out: they are not signing made without MoonLink.
func loadGitConfig(sys app.System, own string) ([]configEntry, error) {
	path, text, err := readGlobalGitConfig(sys)
	if err != nil {
		return nil, err
	}
	var entries []configEntry
	expandGitConfig(sys, path, text, nil, &entries)
	return slices.DeleteFunc(entries, func(e configEntry) bool {
		return slices.ContainsFunc(e.via, func(inc *gitInclude) bool { return inc.file == own })
	}), nil
}

// expandGitConfig appends the entries of text, the content of file, to out,
// each followed by the entries of the file it includes, if any; via are the
// includes that brought file in.
func expandGitConfig(sys app.System, file, text string, via []*gitInclude, out *[]configEntry) {
	for _, e := range parseGitConfig(text) {
		*out = append(*out, configEntry{e, file, via})
		cond, ok := includeOf(e)
		if !ok || len(via) >= maxIncludeDepth {
			continue
		}
		path := untilde(sys, e.value)
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(file), path)
		}
		data, err := sys.ReadFile(path)
		if err != nil {
			continue
		}
		expandGitConfig(sys, path, string(data), append(slices.Clone(via), &gitInclude{condition: cond, file: path}), out)
	}
}

// includeOf reports whether e includes a file, and its condition ("" for
// include.path).
func includeOf(e gitEntry) (condition string, ok bool) {
	if e.key != "path" || e.value == "" {
		return "", false
	}
	switch {
	case e.section == "include" && e.subsection == "":
		return "", true
	case e.section == "includeif":
		return e.subsection, true
	}
	return "", false
}

// signingEval evaluates the expanded global git config for one profile's
// remote URLs.
type signingEval struct {
	sys     app.System
	entries []configEntry
	urls    []string
}

// applies reports whether e applies to the profile's repositories; gitdir
// decides each gitdir include.
func (ev signingEval) applies(e *configEntry, gitdir func(*gitInclude) bool) bool {
	for _, inc := range e.via {
		switch {
		case inc.condition == "":
		case inc.byDirectory():
			if !gitdir(inc) {
				return false
			}
		default:
			pattern, ok := strings.CutPrefix(inc.condition, "hasconfig:remote.*.url:")
			if !ok || !slices.ContainsFunc(ev.urls, func(u string) bool { return wildmatch(pattern, u) }) {
				return false
			}
		}
	}
	return true
}

// signingConfig is the last applying entry of each signing key, or nil.
type signingConfig struct{ format, gpgsign, key *configEntry }

// signs reports whether c signs commits with SSH.
func (c signingConfig) signs() bool {
	return c.format != nil && strings.EqualFold(c.format.value, "ssh") && c.gpgsign != nil && gitBool(c.gpgsign.value)
}

// effective is the signing config of the profile's repositories, with
// gitdir deciding each gitdir include.
func (ev signingEval) effective(gitdir func(*gitInclude) bool) signingConfig {
	var c signingConfig
	for i := range ev.entries {
		e := &ev.entries[i]
		if !ev.applies(e, gitdir) {
			continue
		}
		switch e.section + "." + e.key {
		case "gpg.format":
			c.format = e
		case "commit.gpgsign":
			c.gpgsign = e
		case "user.signingkey":
			c.key = e
		}
	}
	return c
}

// lastKey is the last user.signingkey inc brings in that applies to the
// profile's repositories when inc and every other gitdir include do.
func (ev signingEval) lastKey(inc *gitInclude) *configEntry {
	var key *configEntry
	for i := range ev.entries {
		e := &ev.entries[i]
		if e.section == "user" && e.key == "signingkey" && slices.Contains(e.via, inc) && ev.applies(e, everyGitdir) {
			key = e
		}
	}
	return key
}

// source names where e comes from: its file, after the innermost includeIf
// that brought it in.
func (ev signingEval) source(e *configEntry) string {
	file := Tilde(ev.sys, e.file)
	for i := len(e.via) - 1; i >= 0; i-- {
		inc := e.via[i]
		if inc.condition == "" {
			continue
		}
		s := "includeIf " + gitSubsection(inc.condition) + " (" + file + ")"
		if inc.byDirectory() {
			s += ", which applies by directory"
		}
		return s
	}
	return file
}

// signingKey is a resolved user.signingkey: the public key and how to
// show it.
type signingKey struct{ pub, name string }

// readSigningKey resolves a user.signingkey value as git does for SSH: a
// literal key ("key::<key>", or a bare "ssh-…" key), or the path of a
// public key, or of a private key whose .pub sibling is read. git resolves
// a relative path in each repository, so it cannot be resolved here.
func readSigningKey(sys app.System, value string) (signingKey, error) {
	literal, ok := strings.CutPrefix(value, "key::")
	if ok || strings.HasPrefix(value, "ssh-") {
		if !ok {
			literal = value
		}
		pub, ok := publicKey(literal)
		if !ok {
			return signingKey{}, errors.New("is not an SSH public key")
		}
		fp, _ := fingerprint(pub)
		return signingKey{pub, "literal " + strings.Fields(pub)[0] + " " + fp}, nil
	}
	path := untilde(sys, value)
	if !filepath.IsAbs(path) {
		return signingKey{}, errors.New("is a relative path, which git resolves in each repository, so it cannot be checked")
	}
	name := Tilde(sys, path)
	data, err := sys.ReadFile(path)
	if err == nil {
		if pub, ok := publicKey(string(data)); ok {
			return signingKey{pub, name}, nil
		}
		if !strings.HasSuffix(path, ".pub") {
			data, err = sys.ReadFile(path + ".pub")
		}
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return signingKey{}, errors.New("does not exist")
	case err != nil:
		return signingKey{}, fmt.Errorf("cannot be read: %w", err)
	}
	pub, ok := publicKey(string(data))
	if !ok {
		return signingKey{}, errors.New("is not an SSH public key")
	}
	return signingKey{pub, name}, nil
}

// publicKey parses an authorized_keys-style public key as "<type>
// <base64>", or reports false.
func publicKey(text string) (string, bool) {
	pub, err := normalizeKey(text)
	if err != nil {
		return "", false
	}
	typ := strings.Fields(pub)[0]
	if !strings.HasPrefix(typ, "ssh-") && !strings.HasPrefix(typ, "ecdsa-") && !strings.HasPrefix(typ, "sk-") {
		return "", false
	}
	if _, err := fingerprint(pub); err != nil {
		return "", false
	}
	return pub, true
}

// gitBool reads a git boolean value.
func gitBool(v string) bool {
	switch strings.ToLower(v) {
	case "true", "yes", "on":
		return true
	case "false", "no", "off", "":
		return false
	}
	n, err := strconv.Atoi(v)
	return err == nil && n != 0
}

// wildmatch matches text against a git glob pattern as git's wildmatch
// does with WM_PATHNAME, which includeIf "hasconfig:remote.*.url:…" uses:
// "*", "?", and "[…]" never match "/"; "**" matches across "/" only as a
// whole path component ("**/", "/**/", or a trailing "/**").
func wildmatch(pattern, text string) bool { return dowild(pattern, 0, text) }

// dowild matches text against pat from pat[pi], as git's dowild does.
func dowild(pat string, pi int, text string) bool {
	for ; pi < len(pat); pi++ {
		c := pat[pi]
		if c == '*' {
			start := pi
			for pi < len(pat) && pat[pi] == '*' {
				pi++
			}
			rest := pat[pi:]
			matchSlash := false
			if pi-start >= 2 && (start == 0 || pat[start-1] == '/') &&
				(rest == "" || rest[0] == '/' || strings.HasPrefix(rest, "\\/")) {
				if rest != "" && rest[0] == '/' && dowild(pat, pi+1, text) {
					return true
				}
				matchSlash = true
			}
			if rest == "" {
				return matchSlash || !strings.Contains(text, "/")
			}
			for i := 0; i < len(text); i++ {
				if dowild(pat, pi, text[i:]) {
					return true
				}
				if !matchSlash && text[i] == '/' {
					return false
				}
			}
			return false
		}
		if text == "" {
			return false
		}
		switch c {
		case '\\':
			if pi+1 < len(pat) {
				pi++
			}
			if text[0] != pat[pi] {
				return false
			}
		case '?':
			if text[0] == '/' {
				return false
			}
		case '[':
			end, ok := matchClass(pat, pi, text[0])
			if !ok {
				return false
			}
			pi = end
		default:
			if text[0] != c {
				return false
			}
		}
		text = text[1:]
	}
	return text == ""
}

// matchClass matches ch against the bracket expression starting at
// pat[open]; end is the index of its closing "]". A "/" never matches.
func matchClass(pat string, open int, ch byte) (end int, ok bool) {
	i := open + 1
	negated := i < len(pat) && (pat[i] == '!' || pat[i] == '^')
	if negated {
		i++
	}
	matched := false
	for first := true; i < len(pat); first = false {
		c := pat[i]
		if c == ']' && !first {
			return i, matched != negated && ch != '/'
		}
		if c == '\\' && i+1 < len(pat) {
			i++
			c = pat[i]
		}
		if i+2 < len(pat) && pat[i+1] == '-' && pat[i+2] != ']' {
			hi := pat[i+2]
			if hi == '\\' && i+3 < len(pat) {
				i++
				hi = pat[i+2]
			}
			matched = matched || (c <= ch && ch <= hi)
			i += 3
			continue
		}
		matched = matched || c == ch
		i++
	}
	return 0, false
}
