package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/share"
)

// addressWait is how long kp waits for the first certificate: Let's Encrypt
// has to see what the web server wrote into the domain's DNS.
const addressWait = 3 * time.Minute

// The address of the shared document search (Frank, 1 Jan 2027: all of it
// in kp): a name such as search.example.org, at which the computers of other
// people reach the search by https. A web server in a container of its own
// (apps.AddressUp) answers there, gets the certificate, and passes on to the
// search. It runs as long as the search is shared, and the service that
// keeps the search running keeps it too (shareKeep).

// addressCmd is kp share address.
func (a *App) addressCmd() *cobra.Command {
	var from []string
	cmd := &cobra.Command{
		Use:   "address [<name>]",
		Short: "give the search an address for other computers",
		Long: "Gives the search you share an address at which other computers reach it, such as\n" +
			"search.example.org. A web server on this computer, Caddy, answers there by\n" +
			"https, and gets the certificate from Let's Encrypt by itself.\n\n" +
			"It takes a domain of yours whose DNS is at Cloudflare:\n" +
			"  • a record of type A for the name, with the address of this computer, and\n" +
			"    without Cloudflare's proxy (DNS only)\n" +
			"  • an API token for the domain, with the permissions Zone: Read and DNS: Edit.\n" +
			"    kp share address asks for it.\n\n" +
			"The address lets in every computer that reaches this one, with a search key.\n" +
			"With --from, only the computers of one network, and with --from again, of one\n" +
			"more. --from all lets in every computer again.\n\n" +
			"Without a name, it shows the address the search has.\n\n" +
			"The guide: https://skkgsb.github.io/kingo-pod/sharing-guide/",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 1 {
				return a.shareAddress(c.Context(), args[0], from)
			}
			if len(from) > 0 {
				return usageError{"--from needs the name of the address too: kp share address <name> --from <network>"}
			}
			return a.showAddress(c.Context())
		},
	}
	cmd.Flags().StringArrayVar(&from, "from", nil, "let in only this `network`, such as 192.0.2.0/24")
	cmd.AddCommand(&cobra.Command{
		Use:   "off",
		Short: "take the address away; the search stays shared",
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, _ []string) error { return a.shareAddressOff(c.Context()) },
	})
	return cmd
}

// addressFiles makes what the container of the address reads (share.Address)
// as the list says now; an error while there is none, or the search is not
// shared.
func (a *App) addressFiles() (dir, sum string, err error) {
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		return "", "", err
	}
	if s.Address == nil || len(s.Now()) == 0 {
		return "", "", errors.New("the search has no address now")
	}
	dir = a.Places.ShareAddress()
	sum, err = s.Address.Write(dir, apps.SearchPort)
	return dir, sum, err
}

// shareAddress is kp share address <name>.
func (a *App) shareAddress(ctx context.Context, want string, from []string) error {
	m, err := a.canShare()
	if err != nil {
		return err
	}
	name, err := share.CheckAddress(want)
	if err != nil {
		return err
	}
	networks, err := share.CheckNetworks(from)
	if err != nil {
		return err
	}
	s, err := share.Load(a.Places.ShareFile())
	switch {
	case err != nil:
		return err
	case len(s.People) == 0:
		return notShared(s, "")
	case !s.On:
		return errors.New("you do not share the search now. Share it first: kp share on")
	}
	if err := a.mayOpenPort(ctx, m); err != nil {
		return err
	}
	if err := a.askCloudflareKey(ctx, name); err != nil {
		return err
	}
	s, err = a.changeShare(func(s *share.List) error {
		if s.Address == nil {
			s.Address = &share.Address{}
		}
		s.Address.Name = name
		if len(from) > 0 { // without --from the networks stay, also for another name
			s.Address.From = networks
		}
		return nil
	})
	if err != nil {
		return err
	}
	at := s.Address
	fmt.Fprintf(a.Err, "kingo-pod starts a web server for %s and waits for its certificate, %.0f minutes at most …\n", at.Name, addressWait.Minutes())
	// after kp down --all, neither the search nor the service runs
	err = cmp.Or(m.SearchUp(ctx, a.Places.SearchAccess(), searchDoor{a: a}), a.shareService("start"))
	var cert share.Certificate
	if err == nil {
		// without an answer, or with a late certificate, its web server
		// starts anew: it tries at once then, with what is right by now
		was, silent := a.AskAddress(ctx, name)
		cert, err = a.addressStart(ctx, m, name, silent != nil || a.late(was), addressWait)
	}
	if err != nil && !cert.Until.IsZero() { // it answers, with the certificate of before
		return fmt.Errorf("the search answers at %s, but its certificate is good only until %s, and no new one came: %w. kingo-pod goes on trying, and kp share says how it is", at.URL(), cert.Until.Format("2 Jan 2006"), err)
	}
	if err != nil {
		return fmt.Errorf("the search does not answer at %s yet: %w. kingo-pod goes on trying, and kp share says how it is", at.URL(), err)
	}
	fmt.Fprintf(a.Out, "✓ The document search has an address for other computers: %s\n", at.URL())
	fmt.Fprintf(a.Out, "  It lets in %s, with a search key. Its certificate is good until %s, and a new one comes by itself.\n", letsIn(at), cert.Until.Format("2 Jan 2006"))
	fmt.Fprintln(a.Out, "  What a person needs to search from another computer: kp share show <person>")
	if line := a.leadsHere(ctx, at.Name); line != "" {
		fmt.Fprintln(a.Err, line)
	}
	return nil
}

// mayOpenPort makes sure that a program of this user may open the port of
// an https address, and that no program holds it but kingo-pod's own web
// server.
func (a *App) mayOpenPort(ctx context.Context, m *apps.Manager) error {
	if text, err := os.ReadFile(a.PortStart); err == nil {
		if first, err := strconv.Atoi(strings.TrimSpace(string(text))); err == nil && first > apps.Address.Port {
			return fmt.Errorf("an https address needs port %[1]d, and on this computer only root may open it. This line lets all your programs open the ports from %[1]d up. Type it, then kp share address again. Nothing changed\n\n  echo 'net.ipv4.ip_unprivileged_port_start=%[1]d' | sudo tee %[2]s && sudo sysctl --system\n", apps.Address.Port, a.PortFile)
		}
	}
	if on, err := m.AddressOn(ctx); err != nil || on || !apps.PortTaken(apps.Address.Port) {
		return err
	}
	return fmt.Errorf("%w. Most likely it is a web server. To see which one: sudo ss -ltnp 'sport = :%d'. Nothing changed", &apps.PortError{App: apps.Address.Label, Port: apps.Address.Port}, apps.Address.Port)
}

// askCloudflareKey asks for the API token that lets the web server write
// into the DNS of name's domain, and keeps it once Cloudflare takes it.
// Enter alone keeps the one of before.
func (a *App) askCloudflareKey(ctx context.Context, name string) error {
	dir := a.Places.ShareAddress()
	has := share.HasKey(dir)
	ask := fmt.Sprintf("Paste the API token of Cloudflare for the domain of %s (Zone: Read, DNS: Edit), then press Enter.", name)
	if has {
		ask += " Enter alone keeps the one kingo-pod has."
	}
	key, err := a.askSecret(ask + " It stays hidden on the screen.")
	switch {
	case err != nil:
		return err
	case key == "" && has:
		return nil
	case key == "":
		return errors.New("without an API token of Cloudflare, the address gets no certificate. Nothing changed")
	}
	if err := share.CheckKey(ctx, a.HTTP, a.providerURL(share.CloudflareURL), name, key); err != nil {
		return fmt.Errorf("%w. Nothing changed", err)
	}
	return share.KeepKey(dir, key)
}

// late reports whether a new certificate should have come by now in the
// place of cert.
func (a *App) late(cert share.Certificate) bool { return !a.Now().Before(cert.Late) }

// seeWhy is where to look when the web server says nothing of what is wrong.
const seeWhy = "see why with podman logs " + apps.AddressContainer

// addressStart starts the container of the address name (apps.AddressUp),
// and waits until the search answers there, with a certificate that other
// computers trust, at most limit; with again, until that one is not late.
func (a *App) addressStart(ctx context.Context, m *apps.Manager, name string, again bool, limit time.Duration) (share.Certificate, error) {
	if err := m.AddressUp(ctx, a.addressFiles, again); err != nil {
		return share.Certificate{}, err
	}
	for end := time.Now().Add(limit); ; {
		cert, err := a.AskAddress(ctx, name)
		if err == nil {
			if !again || !a.late(cert) {
				return cert, nil
			}
			err = errors.New(seeWhy)
		}
		if runs, rerr := m.AddressRuns(ctx, a.addressFiles); rerr != nil {
			return cert, rerr
		} else if trouble := m.AddressTrouble(ctx); trouble != "" {
			return cert, errors.New(trouble)
		} else if !runs {
			return cert, errors.New("its web server ended")
		} else if time.Now().After(end) {
			return cert, err
		}
		time.Sleep(min(a.ShareEvery, time.Second))
	}
}

// letsIn says whom the address lets in.
func letsIn(at *share.Address) string {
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

// showAddress is kp share address alone.
func (a *App) showAddress(ctx context.Context) error {
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		return err
	}
	a.sayAddress(s.Address)
	if s.On {
		a.checkAddress(ctx, s.Address)
	}
	return nil
}

// sayAddress says which address the search has.
func (a *App) sayAddress(at *share.Address) {
	if at == nil {
		fmt.Fprintln(a.Out, "The document search has no address for other computers. To give it one: kp share address <name>, such as search.example.org")
		return
	}
	fmt.Fprintf(a.Out, "Address: %s, for %s\n", at.URL(), letsIn(at))
}

// checkAddress says what is wrong with the address now, if anything is.
func (a *App) checkAddress(ctx context.Context, at *share.Address) {
	if at == nil {
		return
	}
	cert, err := a.AskAddress(ctx, at.Name)
	if err == nil && !a.late(cert) {
		return
	}
	trouble := ""
	if m, merr := a.manager(""); merr == nil {
		trouble = m.AddressTrouble(ctx)
	}
	if err != nil {
		fmt.Fprintf(a.Out, "! The search does not answer there: %s\n", cmp.Or(trouble, err.Error()))
		return
	}
	fmt.Fprintf(a.Out, "! Its certificate is good only until %s, and no new one came: %s\n", cert.Until.Format("2 Jan 2006"), cmp.Or(trouble, seeWhy))
}

// addressLook starts the container of the address again when it does not
// run as it should, and says why it ended: one step of kp share keep.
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

// addressEnd stops the container of the address: with the sharing, and at
// kp down --all. Its certificate stays for the next start.
func (a *App) addressEnd(ctx context.Context) error {
	if !isDir(a.Places.ShareAddress()) {
		return nil // it never had one
	}
	m, err := a.manager("")
	if errors.Is(err, apps.ErrNoPodman) {
		return nil
	}
	if err == nil {
		_, err = m.AddressStop(ctx)
	}
	if err != nil {
		return fmt.Errorf("the web server of the address did not stop: %w", err)
	}
	return nil
}

// shareAddressOff is kp share address off. It does all its steps also when
// the list has no address: one before may have ended halfway.
func (a *App) shareAddressOff(ctx context.Context) error {
	var was *share.Address
	if _, err := a.changeShare(func(s *share.List) error { was, s.Address = s.Address, nil; return nil }); err != nil {
		return err
	}
	if isDir(a.Places.ShareAddress()) {
		m, err := a.manager("")
		if err == nil {
			err = m.AddressRemove(ctx, true)
		}
		if err != nil && !errors.Is(err, apps.ErrNoPodman) {
			return fmt.Errorf("the web server of the address is still there: %w. To try again: kp share address off", err)
		}
		if err := os.RemoveAll(a.Places.ShareAddress()); err != nil {
			return err
		}
	}
	if was == nil {
		fmt.Fprintln(a.Out, "The document search has no address for other computers.")
	} else {
		fmt.Fprintf(a.Out, "✓ The search does not answer at %s any more. kingo-pod deleted the certificate and the API token of Cloudflare.\n", was.URL())
		fmt.Fprintln(a.Out, "  At Cloudflare, the record in the DNS and the API token are still there. Delete them if nothing else uses them.")
	}
	a.sayPortsOpen()
	return nil
}

// sayPortsOpen names what may stay open after the address: the line that kp
// share address showed (mayOpenPort) lets all programs open its port, and
// only root can take it back.
func (a *App) sayPortsOpen() {
	if _, err := os.Stat(a.PortFile); err != nil {
		return
	}
	fmt.Fprintf(a.Out, "  All programs on this computer may still open the ports from %d up, as the address of the search needed it. If nothing else does: sudo rm %s && sudo sysctl net.ipv4.ip_unprivileged_port_start=1024\n", apps.Address.Port, a.PortFile)
}

// sayAddressStays says what stays of the address at while nobody is on the
// list.
func (a *App) sayAddressStays(at *share.Address) {
	if at != nil {
		fmt.Fprintf(a.Out, "  Its address %s and the API token of Cloudflare stay for the next person. To delete them: kp share address off\n", at.URL())
	}
}
