package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/login"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
)

// kp login: the Claude login of kpcl and the other shortcuts with l, to see and to end (plan of
// step 6, part 6h; Frank, 5 Dec 2026: "Jetzt, nur für Claude"; kingo 1.x had
// kingo claude --logout). OpenCode with a ChatGPT login (kpol) comes after
// v2.0.0: at the login OpenCode checks the signature of OpenAI's ID token,
// which nono always replaces (Skizze, "kpol: P1 scheitert schon im
// Quellcode").
func (a *App) loginCmd() *cobra.Command {
	var state string
	store := &cobra.Command{
		Use:    "store",
		Short:  "keep the Claude login, for the sandbox (nono) only",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return a.loginStore(state)
		},
	}
	store.Flags().StringVar(&state, "state", "", "kingo-pod's state folder, a full path")
	cmd := &cobra.Command{
		Use:   "login [logout]",
		Short: "your Claude login for kpcl: see it, or log out",
		Long: "Your Claude login for kpcl and the other shortcuts with l.\n" +
			"Without one, kpcl asks you to log in.\n" +
			"In a terminal, kp login asks whether to log out. The direct forms:\n" +
			"  kp login          whether this laptop has your Claude login\n" +
			"  kp login logout   log out: kingo-pod forgets your login on this laptop",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.login(args)
		},
	}
	cmd.AddCommand(store)
	return cmd
}

// loginStore answers one request of nono to kp's store of the login (part
// M, login.Serve). nono gives it no environment but HOME, so the profile
// names kp's state folder (--state): a student's XDG_STATE_HOME would put
// it elsewhere.
func (a *App) loginStore(state string) error {
	p := a.Places
	if state != "" {
		if !filepath.IsAbs(state) {
			return usageError{fmt.Sprintf("kp login store --state takes a full path, not %q", state)}
		}
		p.State = state
	}
	return login.Serve(context.Background(), a.In, a.Out, p.ClaudeLogin(), a.Now, login.Renew(a.HTTP, a.ClaudeTokenURL))
}

func (a *App) login(args []string) error {
	what := ""
	if len(args) > 0 {
		what = args[0]
	}
	switch what {
	case "logout":
		return a.logout()
	case "":
	default:
		return usageError{fmt.Sprintf("kp login takes logout, or nothing, not %q", what)}
	}
	if !a.claudeLogin() {
		fmt.Fprintln(a.Out, "This laptop has no Claude login for kpcl. kpcl asks you to log in when it starts.")
		return nil
	}
	fmt.Fprintln(a.Out, "This laptop has your Claude login for kpcl and the other shortcuts with l.")
	if !a.interactive() {
		fmt.Fprintln(a.Out, "To log out, run: kp login logout")
		return nil
	}
	yes, err := a.confirmWith("Log out of Claude?", "kingo-pod forgets your login on this laptop. Your Claude account stays as it is. kpcl then asks you to log in again.")
	if err != nil {
		return err
	}
	if !yes {
		fmt.Fprintln(a.Out, "Nothing changed.")
		return nil
	}
	return a.logout()
}

// logout forgets the Claude login: the real tokens in kp's file
// (internal/login) and in nono's, where kp 2.0.0-rc.25 and before had
// them (nono has no command to forget them, sandbox.LoginStore), and the
// stand-ins in kingo's folders. The sessions that run lose the login
// once their nono asks kp again (login.Forget).
func (a *App) logout() error {
	// nono's first: a file of another format changes nothing
	gone, err := a.forgetOldLogin()
	if err != nil {
		return err
	}
	// a renewal holds kp's file at most as long as nono lets it run
	ctx, cancel := context.WithTimeout(context.Background(), sandbox.LoginTimeoutSeconds*time.Second)
	defer cancel()
	had, err := login.Forget(ctx, a.Places.ClaudeLogin())
	if err != nil {
		return fmt.Errorf("%w%s", err, notLoggedOut)
	}
	removed := 0
	for _, f := range a.claudeLoginFiles() {
		err := os.Remove(f)
		switch {
		case err == nil:
			removed++
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("kingo-pod could not delete %s: %w", a.short(f), err)
		}
	}
	// kpc takes a key again where it took the login (Frank, 13 Dec 2026)
	projects := a.changeProjects(func(p *project.Project) bool { return p.Forget(project.Login) })
	a.Log.Info("logout", "kp", had, "nono", gone, "files", removed, "projects", projects)
	const keysAgain = "kpc takes your keys again in the projects where it took your login."
	switch none := !had && gone == 0 && removed == 0; {
	case none && !projects:
		fmt.Fprintln(a.Out, "This laptop had no Claude login for kpcl. Nothing changed.")
	case none:
		fmt.Fprintln(a.Out, "This laptop had no Claude login for kpcl. "+keysAgain)
	default:
		fmt.Fprintln(a.Out, "✓ kingo-pod logged you out of Claude on this laptop. kpcl asks you to log in again when it starts.")
		if projects {
			fmt.Fprintln(a.Out, "  "+keysAgain)
		}
	}
	return nil
}

// claudeLoginFiles are where kpcl's stand-ins for the login may lie: each
// project's file (agent.LoginFile), and the shared one of kp 2.0.0-rc.25
// and before, which the projects' files were links to.
func (a *App) claudeLoginFiles() []string {
	shared := agent.LoginDir(a.Places)
	out := []string{filepath.Join(shared, ".credentials.json")}
	entries, _ := os.ReadDir(filepath.Dir(shared))
	for _, e := range entries {
		if e.IsDir() && e.Name() != filepath.Base(shared) {
			out = append(out, filepath.Join(filepath.Dir(shared), e.Name(), ".credentials.json"))
		}
	}
	return out
}

// claudeLogin reports whether this laptop holds a Claude login: real
// tokens in kp's file or in nono's, which outlive Claude Code's own
// /logout (code review of 6o), or one of those files with Claude Code's
// claudeAiOauth and a token. A file without one, such as {}, is no login
// (code review of 6h). A file kingo-pod cannot read counts, so that kp
// login offers to log out of it, and logout says what is wrong with it.
func (a *App) claudeLogin() bool {
	if has, err := login.Has(a.Places.ClaudeLogin()); has || err != nil {
		return true
	}
	if tokens, err := sandbox.LoginTokens(sandbox.LoginStore(a.Getenv, a.Places.Home), sandbox.ClaudeProvider, sandbox.ClaudeRoute); len(tokens) > 0 || err != nil {
		return true
	}
	for _, f := range a.claudeLoginFiles() {
		if fi, err := os.Stat(f); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if _, o, err := readClaudeLogin(f); err != nil || o != (claudeOauth{}) {
			return true
		}
	}
	return false
}

// claudeOauth is Claude Code's login in its .credentials.json: its tokens,
// which are stand-ins with kp's profile.
type claudeOauth struct{ AccessToken, RefreshToken string }

// readClaudeLogin reads Claude Code's login from its file at path: as
// Claude Code wrote it, and its tokens; the zero claudeOauth when the
// file holds none.
func readClaudeLogin(path string) (json.RawMessage, claudeOauth, error) {
	var v struct {
		ClaudeAiOauth json.RawMessage `json:"claudeAiOauth"`
	}
	var o claudeOauth
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	if err == nil && v.ClaudeAiOauth != nil {
		err = json.Unmarshal(v.ClaudeAiOauth, &o)
	}
	return v.ClaudeAiOauth, o, err
}

// notLoggedOut ends the words of a logout that changed nothing.
const notLoggedOut = ". kingo-pod did not log you out. Send this line and the output of kp status --all to your teacher"

// oldLoginLock is the lock that a kpcl of kp 2.0.0-rc.25 and before holds
// while its session runs, in kp's state folder. kp's own sessions no
// longer take it.
const oldLoginLock = "claude-login.lock"

// oldLoginTurn is the lock that a kp of now holds while it moves or
// forgets the login in nono's file, in kp's state folder: two of them
// wait for each other there, so that only a kpcl of rc.25 holds
// oldLoginLock when the next one looks.
const oldLoginTurn = "claude-login-old.lock"

// holdOldLock holds oldLoginLock, after oldLoginTurn, until the func it
// gives is called, so that no kpcl of kp 2.0.0-rc.25 and before starts
// meanwhile. While such a kpcl runs, it fails: that session's nono writes
// the tokens it holds back into nono's file when it renews them (code
// review of M2). A lock that no kp can take holds nothing back.
func (a *App) holdOldLock() (func(), error) {
	turn, err := fsx.Lock(filepath.Join(a.Places.State, oldLoginTurn))
	if err != nil {
		turn = func() {}
	}
	old := filepath.Join(a.Places.State, oldLoginLock)
	if _, err := os.Lstat(old); err != nil { // only a lock that is there: TryLock would make one
		return turn, nil
	}
	unlock, err := fsx.TryLock(old)
	switch {
	case errors.Is(err, fsx.ErrHeld):
		turn()
		return nil, errors.New("a session of an older kingo-pod with your Claude login is open. Close it first")
	case err != nil:
		return turn, nil
	}
	return func() { unlock(); turn() }, nil
}

// forgetOldLogin deletes the Claude login from nono's file, where kp
// 2.0.0-rc.25 and before kept it, and reports how many tokens it deleted
// (sandbox.ForgetLogin).
func (a *App) forgetOldLogin() (int, error) {
	unlock, err := a.holdOldLock()
	if err != nil {
		return 0, fmt.Errorf("%w, then log out", err)
	}
	defer unlock()
	gone, err := sandbox.ForgetLogin(sandbox.LoginStore(a.Getenv, a.Places.Home), sandbox.ClaudeProvider, sandbox.ClaudeRoute)
	if err != nil {
		return 0, fmt.Errorf("%w%s", err, notLoggedOut)
	}
	return gone, nil
}

// moveOldLogin moves the Claude login of kp 2.0.0-rc.25 and before from
// nono's file into kp's (login.Adopt), at kpcl's start: since part M2,
// nono no longer reads its own file in kp's sandboxes. The tokens then
// leave nono's file. Claude Code's stand-ins come from every file of the
// login, as claudeLoginFiles has them: Claude Code 2.1.326 writes its file
// anew (a new file, then a rename), so the project where a student logged
// in holds the login in place of kp's link. While a kpcl of such a kp
// runs, moveOldLogin refuses (holdOldLock). Whatever else keeps the login
// where it is, kpcl starts, and Claude Code asks for a new login.
func (a *App) moveOldLogin(ctx context.Context) error {
	path := a.Places.ClaudeLogin()
	if has, err := login.Has(path); has || err != nil { // Adopt touches no file it cannot read
		return nil
	}
	var held []string
	for _, f := range a.claudeLoginFiles() {
		if _, o, err := readClaudeLogin(f); err == nil && o != (claudeOauth{}) {
			held = append(held, o.AccessToken, o.RefreshToken)
		}
	}
	if len(held) == 0 {
		return nil // no login to move
	}
	unlock, err := a.holdOldLock()
	if err != nil {
		return fmt.Errorf("%w, then start kpcl again", err)
	}
	defer unlock()
	nono := sandbox.LoginStore(a.Getenv, a.Places.Home)
	reals, err := sandbox.LoginTokens(nono, sandbox.ClaudeProvider, sandbox.ClaudeRoute)
	if err == nil && len(reals) == 0 {
		return nil
	}
	if err == nil {
		ctx, cancel := context.WithTimeout(ctx, sandbox.LoginTimeoutSeconds*time.Second)
		defer cancel()
		err = login.Adopt(ctx, path, held, reals)
	}
	if err != nil {
		fmt.Fprintf(a.Err, "! kingo-pod could not move your Claude login: %v. Claude Code may ask you to log in again.\n", err)
		return nil
	}
	// one real copy, kp's; else kp login logout deletes them
	_, err = sandbox.ForgetLogin(nono, sandbox.ClaudeProvider, sandbox.ClaudeRoute)
	a.Log.Info("login moved", "nono's file", err)
	return nil
}

// shareLogin gives the project with this ID the Claude login of another
// project (Frank, 14 Dec 2026: "A: kp kopiert"): log in once, and every
// project has it. Claude Code writes its file anew in each project
// (agent.LoginFile), so a link to a file of all projects does not hold
// it. A project keeps its own login while kp keeps the tokens that its
// stand-ins name (login.Holds). Else its file gets the login of the
// newest file of another project that kp keeps the tokens of; every such
// stand-in names kp's tokens, so any project's will do. Only Claude
// Code's claudeAiOauth goes across, and the project's other fields stay.
// Claude Code's /logout deletes its file, so the project then gets the
// login again: kp login logout logs out on this laptop. Without a login
// to give, kp's old link goes, and Claude Code asks for a login.
func (a *App) shareLogin(id string) {
	own := agent.LoginFile(a.Places, id)
	fi, err := os.Lstat(own)
	link := err == nil && fi.Mode()&fs.ModeSymlink != 0
	fields := map[string]json.RawMessage{}
	if err == nil && fi.Mode().IsRegular() {
		data, err := os.ReadFile(own)
		if err != nil || json.Unmarshal(data, &fields) != nil || fields == nil {
			return // a file kp cannot read stays as it is
		}
		if _, ok := a.keptLogin(own); ok {
			return
		}
	}
	theirs := a.newestLogin()
	err = nil
	switch {
	case theirs != nil:
		fields["claudeAiOauth"] = theirs
		var data []byte
		if data, err = json.Marshal(fields); err == nil {
			err = fsx.WriteFile(own, append(data, '\n'), 0o600, 0o700)
		}
	case link: // kp's old link
		err = os.Remove(own)
	}
	a.Log.Info("login shared", "copy", theirs != nil, "error", err)
}

// keptLogin gives Claude Code's login in its file at path, when kp keeps
// the tokens that its stand-ins name.
func (a *App) keptLogin(path string) (json.RawMessage, bool) {
	raw, o, err := readClaudeLogin(path)
	if err != nil || o.AccessToken == "" {
		return nil, false
	}
	holds, err := login.Holds(a.Places.ClaudeLogin(), o.AccessToken, o.RefreshToken)
	return raw, err == nil && holds
}

// newestLogin is the login of the newest file of the login that kp keeps
// the tokens of, or nil.
func (a *App) newestLogin() json.RawMessage {
	type file struct {
		path string
		at   time.Time
	}
	var files []file
	for _, f := range a.claudeLoginFiles() {
		if fi, err := os.Lstat(f); err == nil && fi.Mode().IsRegular() {
			files = append(files, file{f, fi.ModTime()})
		}
	}
	slices.SortFunc(files, func(x, y file) int { return y.at.Compare(x.at) })
	for _, f := range files {
		if raw, ok := a.keptLogin(f.path); ok {
			return raw
		}
	}
	return nil
}
