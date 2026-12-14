// Package login keeps the Claude login of kpcl for nono, one for all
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
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
)

// AccessToken and RefreshToken are the fields of the token endpoint's
// answer that hold Claude's tokens (the profile's response_fields).
const (
	AccessToken  = "access_token"
	RefreshToken = "refresh_token"
)

// heads gives how the stand-in of each field begins. nono takes from kp
// only stand-ins of the shape it would make itself: 64 hex digits after
// the beginning of the field's "format", or after nono_ for a field
// without one (nono 0.83: command_store.rs, valid_visible_phantom).
var heads = map[string]string{AccessToken: sandbox.AccessHead, RefreshToken: "nono_"}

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
var ErrNoLogin = errors.New("kingo-pod has no Claude login for this. Start kpcl again and log in")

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
	f, err := load(path)
	if err != nil {
		f = &File{Version: fileVersion}
	}
	tokens := map[string]Token{}
	out := make([]string, len(fields))
	for i, field := range fields {
		head, known := heads[field.Path]
		if _, twice := tokens[field.Path]; !known || twice || field.Value == "" {
			return nil, fmt.Errorf("the sandbox gave kingo-pod a login it does not know (the field %q)", field.Path)
		}
		s, err := standIn(head)
		if err != nil {
			return nil, err
		}
		tokens[field.Path] = Token{Real: field.Value, StandIns: newest(s, f.Tokens[field.Path].StandIns)}
		out[i] = s
	}
	f.Tokens = tokens
	f.Renewed, f.Expires, f.Scope = time.Time{}, time.Time{}, ""
	return out, save(path, f)
}

// Resolve gives the real access token that standIn names, or "" when it
// names none. The refresh token never leaves kp: only Refresh uses it.
func Resolve(path, standIn string) (string, error) {
	f, err := load(path)
	if err != nil {
		return "", err
	}
	if t := f.Tokens[AccessToken]; slices.Contains(t.StandIns, standIn) {
		return t.Real, nil
	}
	return "", nil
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
// forgets it, and kpcl asks for a new login at its next start. The access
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
	r := f.Tokens[RefreshToken]
	if !slices.Contains(r.StandIns, stand) {
		return Renewed{}, ErrNoLogin
	}
	t := now()
	if !f.Renewed.IsZero() && t.Sub(f.Renewed) < reuse && f.Expires.Sub(t) > reuse {
		return f.renewed(int64(f.Expires.Sub(t)/time.Second), 0), nil
	}
	a, err := renew(ctx, r.Real)
	if errors.Is(err, ErrLoggedOut) {
		delete(f.Tokens, RefreshToken)
		if err := save(path, f); err != nil {
			return Renewed{}, err
		}
	}
	if err != nil {
		return Renewed{}, err
	}
	access := f.Tokens[AccessToken]
	access.Real = a.AccessToken
	if len(access.StandIns) == 0 { // a login without an access token
		s, err := standIn(heads[AccessToken])
		if err != nil {
			return Renewed{}, err
		}
		access.StandIns = []string{s}
	}
	if a.RefreshToken != "" { // else the old one stays good (Claude Code: refresh_token:V=e)
		r.Real = a.RefreshToken
	}
	f.Tokens[AccessToken], f.Tokens[RefreshToken] = access, r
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
// than it allows (TimeoutSeconds), and the system then lets go of its
// lock.
func lock(ctx context.Context, path string) (unlock func(), err error) {
	for {
		unlock, err := fsx.TryLock(path + ".lock")
		if !errors.Is(err, fsx.ErrHeld) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("another kingo-pod holds the file of your Claude login. Try again in a moment")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// standIn is a new stand-in with head: 64 hex digits from 32 random bytes.
func standIn(head string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return head + hex.EncodeToString(b), nil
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
