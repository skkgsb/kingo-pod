package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/serve"
)

// addressWait is how long kp waits for the first certificate: Let's Encrypt
// has to see what the web server wrote into the domain's DNS.
const addressWait = 3 * time.Minute

// The address of the search that others use (Frank, 1 Jan 2027: all of it in
// kp): a name such as search.example.org, at which their computers reach it
// by https. A web server in a container of its own (apps.AddressUp) answers
// there, gets the certificate, and passes on to the search. It runs as long
// as others can search here, and the service that keeps the search running
// keeps it too (serveKeep).

// serveOnCmd is kp search serve on.
func (a *App) serveOnCmd() *cobra.Command {
	var from []string
	cmd := &cobra.Command{
		Use:   "on [<address>]",
		Short: "let them search, at an address for other computers",
		Long: "Lets the people on your list search, also after a restart. With an address, such\n" +
			"as search.example.org, their computers reach this one there: a web server here,\n" +
			"Caddy, answers by https, and gets the certificate from Let's Encrypt by itself.\n\n" +
			"The address takes a domain of yours whose DNS is at Cloudflare:\n" +
			"  • a record of type A for the name, with the address of this computer, and\n" +
			"    without Cloudflare's proxy (DNS only)\n" +
			"  • an API token for the domain, with the permissions Zone: Read and DNS: Edit.\n" +
			"    kingo-pod asks for it.\n\n" +
			"The address lets in every computer that reaches this one, with a search key.\n" +
			"With --from, only the computers of one network, and with --from again, of one\n" +
			"more. --from all lets in every computer again.\n\n" +
			"The guide: https://skkgsb.github.io/kingo-pod/team-search-guide/",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error { return a.serveOn(c.Context(), firstArg(args), from, nil) },
	}
	cmd.Flags().StringArrayVar(&from, "from", nil, "let in only this `network`, such as 192.0.2.0/24")
	return cmd
}

// serveOn is kp search serve on: want is the address, "" for the one of
// before, for which kp asks when there is none. An address that the student
// names kp sets up anew, also the one of before: so a new API token gets in.
// seen is the list as the student saw it in the menu; nil: as it is now. When
// another one counts by the time the student has answered, nothing changes.
func (a *App) serveOn(ctx context.Context, want string, from []string, seen *serve.List) error {
	m, err := a.canServe()
	if err != nil {
		return err
	}
	networks, err := serve.CheckNetworks(from)
	if err != nil {
		return err
	}
	if seen == nil {
		if seen, err = serve.Load(a.Places.ServeFile()); err != nil {
			return err
		}
	}
	var given givenAddress
	if want != "" || seen.Address == nil && a.interactive() {
		if given, err = a.askAddress(ctx, m, want); err != nil {
			return err
		}
	}
	given.from = networks
	s, err := a.changeServing(func(s *serve.List) error {
		if s.On != seen.On || !reflect.DeepEqual(s.Address, seen.Address) {
			return errMeanwhile // also as the networks of seen were to stay, without --from
		}
		none := given.name == "" && s.Address == nil
		switch {
		case none && given.from != nil:
			return usageError{"--from goes with an address, for example: kp search serve on search.example.org --from 192.0.2.0/24"}
		case none && len(s.People) == 0:
			return errors.New("nobody is on your list, and this computer has no address for others. For example: kp search serve add ~/reports kim")
		}
		if err := a.serveReady(); err != nil {
			return err
		}
		if s.On = true; none {
			return nil
		}
		return a.keepAddress(s, given)
	})
	if err != nil {
		return err
	}
	up, err := a.serveStart(ctx, m, s.Address, given.name != "")
	switch {
	case errors.Is(err, errOffMeanwhile):
		return err
	case err != nil:
		return fmt.Errorf("others may search here now, but %w", err)
	}
	where := answersAt(s.Address)
	switch {
	case given.name != "" && up.err != nil:
		return a.addressSilent(s.Address, up)
	case given.name != "":
		a.sayAddressUp(ctx, s.Address, up, true)
		if len(s.People) > 0 {
			fmt.Fprintln(a.Out, "  The message for each person on your list, with this address: kp search serve, then People and their search keys")
		}
	case seen.On || len(s.People) == 0:
		fmt.Fprintf(a.Out, "✓ Others can search here, %s, also after a restart.\n", where)
		a.sayAddressUp(ctx, s.Address, up, false)
	default:
		fmt.Fprintf(a.Out, "✓ %s can search here again, %s.\n", personNames(s.People), where)
		a.sayAddressUp(ctx, s.Address, up, false)
	}
	if len(s.People) == 0 {
		fmt.Fprintln(a.Out, "  Now say who may search what: kp search serve add <folder> <person>")
	}
	a.sayServeLeft(a.Err, s.People...)
	return nil
}

// givenAddress is an address as the student gave it: its name, "" for the one
// on the list, if any; the API token of Cloudflare that its certificate takes,
// "" to keep the one of before; and the networks that it lets in
// (serve.CheckNetworks), nil for those of before, also with another name.
type givenAddress struct {
	name, token string
	from        []string
}

// askAddress asks at which address others reach this computer, unless want
// names it, and for the API token. It changes nothing: keepAddress does.
func (a *App) askAddress(ctx context.Context, m *apps.Manager, want string) (given givenAddress, err error) {
	if want == "" {
		want, err = a.askText("At which address do the others reach this computer? Enter alone: none for now", "search.example.org", nil)
		if err != nil || want == "" {
			return given, err
		}
	}
	if given.name, err = serve.CheckAddress(want); err != nil {
		return given, err
	}
	if err = a.mayOpenPort(ctx, m); err == nil {
		given.token, err = a.askCloudflareKey(ctx, given.name)
	}
	return given, err
}

// keepAddress puts what the student gave on the address of the list s, which
// has one or gets it: all under the lock of the list (changeServing), as
// addressEnd deletes the API token without an address on the list. Without the
// token, which addressEnd may have deleted while the student was asked to keep
// it, this is an error and nothing changes: the web server could not start with
// what the list would say. So the line that enters the token again gives the
// networks again too, if there were any.
func (a *App) keepAddress(s *serve.List, given givenAddress) error {
	if s.Address == nil {
		s.Address = &serve.Address{}
	}
	if given.name != "" {
		s.Address.Name = given.name
	}
	if given.from != nil {
		s.Address.From = given.from
	}
	dir := a.Places.ServeAddress()
	if given.token != "" {
		if err := serve.KeepKey(dir, given.token); err != nil {
			return err
		}
	}
	err := s.Address.Ready(dir)
	if err != nil && given.from != nil {
		err = fmt.Errorf("%w --from %s", err, cmp.Or(strings.Join(given.from, " --from "), "all"))
	}
	return err
}

// addressFiles makes what the container of the address reads (serve.Address)
// as the list says now; an error while there is none, or nobody else can
// search here. It does so under the lock of the list: whoever turned the
// serving off before finds no file of Caddy's, and no web server comes
// (addressEnd).
func (a *App) addressFiles() (dir, sum string, err error) {
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return "", "", err
	}
	defer unlock()
	s, err := serve.Load(a.Places.ServeFile())
	if err != nil {
		return "", "", err
	}
	if s.Address == nil || !s.On {
		return "", "", errors.New("the search has no address now")
	}
	dir = a.Places.ServeAddress()
	sum, err = s.Address.Write(dir)
	return dir, sum, err
}

// addressUp is how the start of the web server of the address went.
type addressUp struct {
	cert serve.Certificate // what it answers with; zero for no answer
	err  error             // why it does not answer yet, or does as before
}

// addressSilent is up's error for the address at, in a sentence.
func (a *App) addressSilent(at *serve.Address, up addressUp) error {
	why := fmt.Errorf("%w. kingo-pod goes on trying, and kp search serve says how it is", up.err)
	switch {
	case up.cert.Until.IsZero():
		return fmt.Errorf("the search does not answer at %s yet: %w", at.Name, why)
	case a.late(up.cert):
		return fmt.Errorf("the search answers at %s, but its certificate is good only until %s, and no new one came: %w", at.Name, day(up.cert.Until), why)
	}
	return fmt.Errorf("the search answers at %s, but its web server could not start anew: %w", at.Name, why)
}

// sayAddressUp says how the address at (nil: none) stands after a start: of
// a new one all of it (fresh), else only what is wrong.
func (a *App) sayAddressUp(ctx context.Context, at *serve.Address, up addressUp, fresh bool) {
	if at == nil {
		return
	}
	if up.err != nil {
		fmt.Fprintf(a.Err, "! %s.\n", upper(a.addressSilent(at, up).Error()))
	} else if fresh {
		fmt.Fprintf(a.Out, "✓ This computer answers at %s now, also after a restart.\n", at.Name)
		fmt.Fprintf(a.Out, "  It lets in %s, with a search key. Its certificate is good until %s, and a new one comes by itself.\n", letsIn(at), day(up.cert.Until))
	}
	if fresh {
		if line := a.leadsHere(ctx, at.Name); line != "" {
			fmt.Fprintln(a.Err, line)
		}
	}
}

// day is a day for the student: 2 Jan 2027.
func day(t time.Time) string { return t.Format("2 Jan 2006") }

// mayOpenPort makes sure that a program of this user may open the port of
// an https address, and that no program holds it but kingo-pod's own web
// server.
func (a *App) mayOpenPort(ctx context.Context, m *apps.Manager) error {
	if text, err := os.ReadFile(a.PortStart); err == nil {
		if first, err := strconv.Atoi(strings.TrimSpace(string(text))); err == nil && first > apps.Address.Port {
			return fmt.Errorf("an https address needs port %[1]d, and on this computer only root may open it. This line lets all your programs open the ports from %[1]d up. Type it, and then your command again. Nothing changed\n\n  echo 'net.ipv4.ip_unprivileged_port_start=%[1]d' | sudo tee %[2]s && sudo sysctl --system\n", apps.Address.Port, a.PortFile)
		}
	}
	if on, err := m.AddressOn(ctx); err != nil || on || !apps.PortTaken(apps.Address.Port) {
		return err
	}
	return fmt.Errorf("%w. Most likely it is a web server. To see which one: sudo ss -ltnp 'sport = :%d'. Nothing changed", &apps.PortError{App: apps.Address.Label, Port: apps.Address.Port}, apps.Address.Port)
}

// askCloudflareKey asks for the API token that lets the web server write
// into the DNS of name's domain: one that Cloudflare takes, or "" for the one
// of before, which Enter alone keeps.
func (a *App) askCloudflareKey(ctx context.Context, name string) (string, error) {
	has := serve.HasKey(a.Places.ServeAddress())
	ask := fmt.Sprintf("Paste the API token of Cloudflare for the domain of %s (Zone: Read, DNS: Edit), then press Enter.", name)
	if has {
		ask += " Enter alone keeps the one kingo-pod has."
	}
	key, err := a.askSecret(ask + " It stays hidden on the screen.")
	switch {
	case err != nil || key == "" && has:
		return "", err
	case key == "":
		return "", errors.New("without an API token of Cloudflare, the address gets no certificate. Nothing changed")
	}
	if err := serve.CheckKey(ctx, a.HTTP, a.providerURL(serve.CloudflareURL), name, key); err != nil {
		return "", fmt.Errorf("%w. Nothing changed", err)
	}
	return key, nil
}

// late reports whether a new certificate should have come by now in the
// place of cert.
func (a *App) late(cert serve.Certificate) bool { return !a.Now().Before(cert.Late) }

// seeWhy is where to look when the web server says nothing of what is wrong.
const seeWhy = "see why with podman logs " + apps.AddressContainer

// addressWaits waits until the search answers at the address at, with a
// certificate that other computers trust, at most limit; with again, until
// that one is not late. It ends once another terminal ended what it waits for
// (endedMeanwhile).
func (a *App) addressWaits(ctx context.Context, m *apps.Manager, at *serve.Address, again bool, limit time.Duration) (serve.Certificate, error) {
	for end := time.Now().Add(limit); ; {
		cert, err := a.AskAddress(ctx, at.Name)
		if err == nil {
			if !again || !a.late(cert) {
				return cert, nil
			}
			err = errors.New(seeWhy)
		}
		runs, rerr := m.AddressRuns(ctx, a.addressFiles)
		if rerr = cmp.Or(rerr, a.endedMeanwhile(at)); rerr != nil {
			return cert, rerr
		} else if trouble := m.AddressTrouble(ctx); trouble != "" {
			return cert, errors.New(trouble)
		} else if !runs {
			return cert, errors.New("its web server ended")
		} else if time.Now().After(end) {
			return cert, err
		}
		time.Sleep(min(a.ServeEvery, time.Second))
	}
}

// letsIn says whom the address lets in.
func letsIn(at *serve.Address) string {
	if len(at.From) == 0 {
		return "every computer that reaches this one"
	}
	return "only computers of " + andList(at.From)
}

// leadsHere is what to do so that other computers find this one under the
// name; "" when it leads here.
func (a *App) leadsHere(ctx context.Context, name string) string {
	mine := addressesHere()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	found, _ := a.LookUp(ctx, name)
	var others []string
	for _, f := range found {
		if slices.Contains(mine, f.Unmap()) {
			return ""
		}
		others = append(others, f.Unmap().String())
	}
	leads := "does not lead to any computer yet"
	if len(others) > 0 {
		leads = "leads to " + andList(others) + ", not to this computer"
	}
	record := ""
	if len(mine) > 0 {
		record = " and the address " + mine[0].String()
	}
	return fmt.Sprintf("! %s %s. In the DNS of its domain, make a record of type A with this name%s, without Cloudflare's proxy (DNS only). A new record takes some minutes.", name, leads, record)
}

// addressesHere are the addresses of this computer in its networks: first
// the one it reaches other computers with, which the kernel names without
// sending anything.
func addressesHere() []netip.Addr {
	var out []netip.Addr
	add := func(ip net.IP) {
		own, ok := netip.AddrFromSlice(ip)
		if own = own.Unmap(); ok && !own.IsLoopback() && !own.IsLinkLocalUnicast() && !slices.Contains(out, own) {
			out = append(out, own)
		}
	}
	if c, err := net.Dial("udp", "192.0.2.1:443"); err == nil {
		add(c.LocalAddr().(*net.UDPAddr).IP)
		c.Close()
	}
	cards, _ := net.InterfaceAddrs()
	for _, at := range cards {
		if n, ok := at.(*net.IPNet); ok {
			add(n.IP)
		}
	}
	return out
}

// checkAddress says what is wrong with the address at now, if anything is.
func (a *App) checkAddress(ctx context.Context, m *apps.Manager, at *serve.Address) {
	if at == nil {
		return
	}
	cert, err := a.AskAddress(ctx, at.Name)
	if err == nil && !a.late(cert) {
		return
	}
	trouble := m.AddressTrouble(ctx)
	if err != nil {
		fmt.Fprintf(a.Out, "! The search does not answer at %s: %s\n", at.Name, cmp.Or(trouble, err.Error()))
		return
	}
	fmt.Fprintf(a.Out, "! The certificate of %s is good only until %s, and no new one came: %s\n", at.Name, day(cert.Until), cmp.Or(trouble, seeWhy))
}

// addressLook starts the container of the address again when it does not
// run as it should, and says why it ended: one step of kp search serve keep.
func (a *App) addressLook(ctx context.Context, m *apps.Manager) error {
	runs, err := m.AddressRuns(ctx, a.addressFiles)
	if err != nil || runs {
		return err
	}
	trouble := m.AddressTrouble(ctx)
	if err := m.AddressUp(ctx, a.addressFiles, false); err != nil || trouble == "" {
		return err
	}
	return fmt.Errorf("the web server of the address ended: %s", trouble)
}

// addressEnd ends the web server of an address that is not to answer now, as
// the list says by the time no start is under way (whileNoStart). With the
// serving off, or a list that cannot be read, its container stops, and the
// certificate stays for the next start. Once the address is off the list, the
// container goes, and the certificate and the API token with it. The list (kp
// search serve) and the service do that too: kp search serve remove may have
// ended after its first step, as with Ctrl-C while it waits for a download in
// another window, and then the web server would go on answering.
//
// As long as no web server started, there is nothing to wait for: the start
// of the search, which comes first, may download for minutes.
func (a *App) addressEnd(ctx context.Context) error {
	dir := a.Places.ServeAddress()
	s, err := serve.Load(a.Places.ServeFile())
	if !isDir(dir) || err == nil && s.On && s.Address != nil {
		return nil // it never had one, or is to answer
	}
	end := func(m *apps.Manager, free func()) error {
		s, err := serve.Load(a.Places.ServeFile())
		switch {
		case err == nil && s.Address == nil:
			if m != nil { // without a container, the files go all the same
				if err := m.AddressRemove(ctx, true); err != nil {
					return fmt.Errorf("the web server of the address is still there: %w", err)
				}
			}
			return os.RemoveAll(dir)
		case m == nil || err == nil && s.On:
			return nil
		}
		free()
		if _, err := m.AddressStop(ctx); err != nil {
			return fmt.Errorf("the web server of the address did not stop: %w", err)
		}
		return nil
	}
	free, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return err
	}
	if !serve.Started(dir) {
		defer free()
		return end(nil, free)
	}
	free()
	return a.whileNoStart(end)
}

// forgetAddress takes the address called name off the list, and deletes what
// belongs to it (addressEnd). The people stay on the list; with nobody on
// it, the serving ends. Before its web server started, nothing but the list
// names the address (serve.NameIn): its files go first then, so that the same
// line ends what an interruption left.
func (a *App) forgetAddress(ctx context.Context, name string) error {
	s, err := a.changeServing(func(s *serve.List) error {
		if s.Address != nil && s.Address.Name != name {
			return errMeanwhile
		}
		s.Address = nil
		s.On = s.Serves()
		if dir := a.Places.ServeAddress(); !serve.Started(dir) {
			if err := os.RemoveAll(dir); err != nil {
				return fmt.Errorf("the files of the address are still there: %w. It stays on your list. To try again: kp search serve remove %s", err, name)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := a.addressEnd(ctx); err != nil {
		return fmt.Errorf("%w. To try again: kp search serve remove %s", err, name)
	}
	if !s.On {
		if err := a.endIdleServing(ctx); err != nil {
			return err
		}
	}
	fmt.Fprintf(a.Out, "✓ This computer does not answer at %s any more. kingo-pod deleted the certificate and the API token of Cloudflare. Your list stays.\n", name)
	fmt.Fprintln(a.Out, "  At Cloudflare, the record in the DNS and the API token are still there. Delete them if nothing else uses them.")
	a.sayPortsOpen()
	return nil
}

// sayPortsOpen names what may stay open after the address: the line that kp
// showed for it (mayOpenPort) lets all programs open its port, and only root
// can take it back.
func (a *App) sayPortsOpen() {
	if _, err := os.Stat(a.PortFile); err != nil {
		return
	}
	fmt.Fprintf(a.Out, "  All programs on this computer may still open the ports from %d up, as the address of the search needed it. If nothing else does: sudo rm %s && sudo sysctl net.ipv4.ip_unprivileged_port_start=1024\n", apps.Address.Port, a.PortFile)
}
