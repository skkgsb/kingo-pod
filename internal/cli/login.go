package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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

// claudeLoginFiles are where kpcl's stand-ins for the login may lie: the
// shared file, and each project's, which is a link to it, or a file where
// Claude Code wrote its login in the link's place (agent.makeLink keeps
// such a file).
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
	if has, err := sandbox.HasLogin(sandbox.LoginStore(a.Getenv, a.Places.Home), sandbox.ClaudeProvider, sandbox.ClaudeRoute); has || err != nil {
		return true
	}
	for _, f := range a.claudeLoginFiles() {
		if fi, err := os.Stat(f); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return true
		}
		var v struct {
			ClaudeAiOauth *struct{ AccessToken, RefreshToken string } `json:"claudeAiOauth"`
		}
		if json.Unmarshal(data, &v) != nil {
			return true
		}
		if o := v.ClaudeAiOauth; o != nil && (o.AccessToken != "" || o.RefreshToken != "") {
			return true
		}
	}
	return false
}

// notLoggedOut ends the words of a logout that changed nothing.
const notLoggedOut = ". kingo-pod did not log you out. Send this line and the output of kp status --all to your teacher"

// oldLoginLock is the lock that a kpcl of kp 2.0.0-rc.25 and before holds
// while its session runs, in kp's state folder. kp's own sessions no
// longer take it.
const oldLoginLock = "claude-login.lock"

// forgetOldLogin deletes the Claude login from nono's file, where kp
// 2.0.0-rc.25 and before kept it, and reports how many tokens it deleted
// (sandbox.ForgetLogin). While a kpcl of such a kp runs, it refuses: that
// session's nono would write the tokens back (code review of M2).
func (a *App) forgetOldLogin() (int, error) {
	old := filepath.Join(a.Places.State, oldLoginLock)
	if _, err := os.Lstat(old); err == nil { // only a lock that is there: TryLock would make one
		unlock, err := fsx.TryLock(old)
		if errors.Is(err, fsx.ErrHeld) {
			return 0, errors.New("a session of an older kingo-pod with your Claude login is open. Close it first, then log out")
		}
		if err == nil { // else no kp can take it either
			defer unlock()
		}
	}
	gone, err := sandbox.ForgetLogin(sandbox.LoginStore(a.Getenv, a.Places.Home), sandbox.ClaudeProvider, sandbox.ClaudeRoute)
	if err != nil {
		return 0, fmt.Errorf("%w%s", err, notLoggedOut)
	}
	return gone, nil
}
