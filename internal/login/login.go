// Package login keeps the Claude login of Claude Code for nono, one for all
// sessions (part M; Frank, 14 Dec 2026: "plane bitte die änderung an kp
// die mehrere anthropic login sessions ermöglicht (idealerweise ohne neues
// login)").
//
// nono 0.83 can leave the tokens of a login to a program outside the
// sandbox ("store": "cmd://…", its credential provider protocol v1). It
// hands that program the real tokens after a login (put), asks it for the
// real token behind a stand-in (resolve), and lets it renew the tokens
// (refresh). kp is that program. Every sandbox then asks the one file
// here. In nono's own file, each sandbox writes all the tokens it holds
// over the others' (nono issues 2087 and 2299), so kp allowed one session
// with the login at a time.
package login

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
)

// shapes gives, by field, what comes before and after the 64 hex digits
// of its stand-in: the field's format around its {}, or nono_ before them
// (sandbox.ClaudeFields).
var shapes = func() map[string][2]string {
	m := map[string][2]string{}
	for _, f := range sandbox.ClaudeFields {
		head, tail, found := strings.Cut(f.Format, "{}")
		if !found {
			head, tail = "nono_", ""
		}
		m[f.Path] = [2]string{head, tail}
	}
	return m
}()

// File is what kp keeps of the login: one file that only the student can
// read, in kp's state folder, where the sandbox cannot reach. That is the
// protection nono's own file of logins has (Frank, 14 Dec 2026: "Datei wie
// heute").
type File struct {
	Version int `json:"version"`
	// Tokens are the real tokens, by the field that held them.
	Tokens map[string]Token `json:"tokens,omitempty"`
	// Renewed is when kp last renewed the tokens itself, Expires when the
	// access token runs out since then, Scope what Anthropic last said it
	// granted. Zero after a login, whose answer nono does not pass on.
	Renewed time.Time `json:"renewed,omitzero"`
	Expires time.Time `json:"expires,omitzero"`
	Scope   string    `json:"scope,omitempty"`
}

// Token is one real token and the stand-ins that name it, newest first.
type Token struct {
	Real     string   `json:"real"`
	StandIns []string `json:"stand_ins"`
}

// Field is one token of a login, as nono got it from the token endpoint.
type Field struct {
	Path  string `json:"path"`
	Value string `json:"value"`
}

const fileVersion = 1

// maxStandIns is how many stand-ins of a token kp keeps, the newest. A
// new login does not take the older ones away: a session that runs may
// still hold one, and it goes on with the new tokens.
const maxStandIns = 16

// reuse: a refresh this soon after kp's last one gets the tokens of that
// one, while they are good for this long still. The sessions share Claude
// Code's file of stand-ins and with it the time the access token runs
// out, so they ask at about the same moment. One renewal then serves all
// of them, and the access token that a session's nono holds right now
// stays the newest.
const reuse = time.Minute

// ErrNoLogin: the stand-in names no token that kp keeps, or kp keeps no
// login at all.
var ErrNoLogin = errors.New("kingo-pod has no Claude login for this. Start Claude Code again and log in")

// Put keeps the tokens of a new login in place of the ones before, and
// gives a new stand-in for each, in the order of fields. A field kp does
// not know, or one that comes twice, is an error, and Put then changes
// nothing. A file kp cannot read does not stop a new login: Put writes a
// new one, since logging in again is what a student does about a broken
// login.
func Put(ctx context.Context, path string, fields []Field) ([]string, error) {
	unlock, err := lock(ctx, path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var old map[string]Token
	if f, err := load(path); err == nil {
		old = f.Tokens
	}
	tokens := map[string]Token{}
	out := make([]string, len(fields))
	for i, field := range fields {
		shape, known := shapes[field.Path]
		if _, twice := tokens[field.Path]; !known || twice || field.Value == "" {
			return nil, fmt.Errorf("the sandbox gave kingo-pod a login it does not know (the field %q)", field.Path)
		}
		out[i] = standIn(shape)
		tokens[field.Path] = Token{Real: field.Value, StandIns: newest(out[i], old[field.Path].StandIns)}
	}
	return out, save(path, &File{Version: fileVersion, Tokens: tokens})
}

// Adopt keeps the login that kp 2.0.0-rc.25 and before left in nono's
// file, so that no student logs in again for part M (part M3). held are
// the stand-ins that Claude Code holds, from each project's file, and
// their shape tells their field; reals are the real tokens of nono's
// file, by stand-in. Each of these stand-ins then names the newest real
// token of its field, and kp resolves and renews them from now on: a
// project that logged in on its own goes on too. Adopt takes only a
// stand-in that nono's file holds, in nono's shape, else nono would not
// take it back from kp. A field without one is an error. When kp keeps a
// login already, Adopt changes nothing; a file it cannot read, which may
// be a newer kp's, is an error.
func Adopt(ctx context.Context, path string, held []string, reals map[string]sandbox.LoginToken) error {
	unlock, err := lock(ctx, path)
	if err != nil {
		return err
	}
	defer unlock()
	f, err := load(path)
	if err != nil || len(f.Tokens) > 0 {
		return err
	}
	tokens := map[string]Token{}
	for field, shape := range shapes {
		var stands []string
		for _, s := range held {
			if fits(shape, s) && reals[s].Real != "" && !slices.Contains(stands, s) {
				stands = append(stands, s)
			}
		}
		if len(stands) == 0 {
			return errors.New("the sandbox's file of logins does not hold the tokens that Claude Code knows")
		}
		slices.SortStableFunc(stands, func(a, b string) int { return cmp.Compare(reals[b].Created, reals[a].Created) })
		tokens[field] = Token{Real: reals[stands[0]].Real, StandIns: stands[:min(len(stands), maxStandIns)]}
	}
	return save(path, &File{Version: fileVersion, Tokens: tokens})
}

// Resolve gives the real access token that standIn names, or "" when it
// names none. The refresh token never leaves kp: only Refresh uses it.
func Resolve(path, standIn string) (string, error) {
	f, err := load(path)
	if err != nil {
		return "", err
	}
	if t := f.Tokens[sandbox.AccessField]; slices.Contains(t.StandIns, standIn) {
		return t.Real, nil
	}
	return "", nil
}

// Holds reports whether the file at path holds both tokens of a login,
// and access and refresh are stand-ins that name them.
func Holds(path, access, refresh string) (bool, error) {
	f, err := load(path)
	if err != nil {
		return false, err
	}
	a, r := f.Tokens[sandbox.AccessField], f.Tokens[sandbox.RefreshField]
	return slices.Contains(a.StandIns, access) && slices.Contains(r.StandIns, refresh), nil
}

// Has reports whether the file at path holds a login.
func Has(path string) (bool, error) {
	f, err := load(path)
	if err != nil {
		return false, err
	}
	return len(f.Tokens) > 0, nil
}

// Forget deletes the file of the login at path, also one kp cannot read,
// and reports whether there was one. A renewal that runs ends first, so
// it never writes the tokens back. The sessions that run lose the login
// once their nono asks kp again (sandbox.LoginCacheSeconds).
func Forget(ctx context.Context, path string) (bool, error) {
	unlock, err := lock(ctx, path)
	if err != nil {
		return false, err
	}
	defer unlock()
	switch err := os.Remove(path); {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("kingo-pod could not delete its file of the Claude login, %s: %w", path, err)
	}
	return true, nil
}

// Renewer asks Anthropic for new tokens with the real refresh token
// (Renew; the tests have their own).
type Renewer func(ctx context.Context, refresh string) (Answer, error)

// Renewed is the answer to a refresh, as nono reads it (OAuthRefresh,
// which refuses a name it does not know): the newest stand-in of each
// token, which stay the same, and what Anthropic said about the new
// tokens, left out where it said nothing.
type Renewed struct {
	StandIns         map[string]string `json:"phantoms"`
	ExpiresIn        int64             `json:"expires_in,omitempty"`
	RefreshExpiresIn int64             `json:"refresh_token_expires_in,omitempty"`
	Scope            string            `json:"scope,omitempty"`
}

// Refresh renews the tokens that stand, a stand-in for the refresh token,
// belongs to, one session at a time; now is the clock, read once Refresh
// has the file to itself. Right after another session renewed them, it
// gives those tokens again.
//
// When Anthropic no longer takes the refresh token (ErrLoggedOut), kp
// forgets it, and Claude Code asks for a new login at its next start. The access
// token stays: the sessions that run go on until it runs out.
func Refresh(ctx context.Context, path, stand string, now func() time.Time, renew Renewer) (Renewed, error) {
	unlock, err := lock(ctx, path)
	if err != nil {
		return Renewed{}, err
	}
	defer unlock()
	f, err := load(path)
	if err != nil {
		return Renewed{}, err
	}
	r := f.Tokens[sandbox.RefreshField]
	if !slices.Contains(r.StandIns, stand) {
		return Renewed{}, ErrNoLogin
	}
	t := now()
	if t.Sub(f.Renewed) < reuse && f.Expires.Sub(t) > reuse { // both zero after a login
		return f.renewed(int64(f.Expires.Sub(t)/time.Second), 0), nil
	}
	a, err := renew(ctx, r.Real)
	if errors.Is(err, ErrLoggedOut) {
		delete(f.Tokens, sandbox.RefreshField)
		if err := save(path, f); err != nil {
			return Renewed{}, err
		}
	}
	if err != nil {
		return Renewed{}, err
	}
	access := f.Tokens[sandbox.AccessField]
	access.Real = a.AccessToken
	if a.RefreshToken != "" { // else the old one stays good (Claude Code: refresh_token:V=e)
		r.Real = a.RefreshToken
	}
	f.Tokens[sandbox.AccessField], f.Tokens[sandbox.RefreshField] = access, r
	f.Renewed, f.Expires = t, time.Time{}
	if a.ExpiresIn > 0 {
		f.Expires = t.Add(time.Duration(a.ExpiresIn) * time.Second)
	}
	if a.Scope != "" { // else the scope stays as Anthropic said it last
		f.Scope = a.Scope
	}
	if err := save(path, f); err != nil {
		return Renewed{}, err
	}
	return f.renewed(a.ExpiresIn, a.RefreshExpiresIn), nil
}

// renewed is the answer to a refresh of f's tokens.
func (f *File) renewed(expiresIn, refreshExpiresIn int64) Renewed {
	out := Renewed{StandIns: map[string]string{}, ExpiresIn: expiresIn, RefreshExpiresIn: refreshExpiresIn, Scope: f.Scope}
	for path, t := range f.Tokens {
		if len(t.StandIns) > 0 {
			out.StandIns[path] = t.StandIns[0]
		}
	}
	return out
}

// lock takes the file at path for this kp alone, and waits while another
// kp has it, until ctx ends: nono kills a store command that takes longer
// than it allows (sandbox.LoginTimeoutSeconds), and the system then lets go of its
// lock.
func lock(ctx context.Context, path string) (func(), error) {
	for {
		unlock, err := fsx.TryLock(path + ".lock")
		switch {
		case err == nil:
			return unlock, nil
		case !errors.Is(err, fsx.ErrHeld):
			return nil, fmt.Errorf("kingo-pod could not take the lock of its file of the Claude login, %s: %w", path+".lock", err)
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("another kingo-pod holds the file of your Claude login. Try again in a moment")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// standInBytes is how many random bytes a stand-in holds, as 64 hex
// digits (nono 0.83: PHANTOM_BODY_HEX_LEN).
const standInBytes = 32

// standIn is a new stand-in of shape: the hex digits of standInBytes
// random bytes, between its head and its tail.
func standIn(shape [2]string) string {
	b := make([]byte, standInBytes)
	rand.Read(b) // never fails (crypto/rand)
	return shape[0] + hex.EncodeToString(b) + shape[1]
}

// fits reports whether s is a stand-in of shape: as many hex digits as
// standIn makes, in either case, between its head and its tail, as nono
// checks one (command_store.rs, valid_visible_phantom).
func fits(shape [2]string, s string) bool {
	body, head := strings.CutPrefix(s, shape[0])
	body, tail := strings.CutSuffix(body, shape[1])
	_, err := hex.DecodeString(body)
	return head && tail && len(body) == hex.EncodedLen(standInBytes) && err == nil
}

// newest puts s before old, and keeps maxStandIns of them.
func newest(s string, old []string) []string {
	out := append([]string{s}, old...)
	return out[:min(len(out), maxStandIns)]
}

// load reads the file at path; no file: no login.
func load(path string) (*File, error) {
	f := &File{Version: fileVersion}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("kingo-pod cannot read its file of the Claude login, %s: %w", path, err)
	}
	if f.Version != fileVersion {
		return nil, fmt.Errorf("kingo-pod's file of the Claude login, %s, has a format this kingo-pod does not know (version %d)", path, f.Version)
	}
	return f, nil
}

// save writes f at path in one step, for the student alone: a session
// that reads it meanwhile gets the old file or the new one.
func save(path string, f *File) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := fsx.WriteFile(path, append(data, '\n'), 0o600, 0o700); err != nil {
		return fmt.Errorf("kingo-pod could not write its file of the Claude login, %s: %w", path, err)
	}
	return nil
}
