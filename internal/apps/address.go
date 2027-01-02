package apps

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"strings"
)

// The address of a document search that other people use too (kp search
// serve on; Frank, 1 Jan 2027: all of it in kp): Caddy, a web server, in a
// container of its own (side.go), from kingo-pod's own image with the
// module for Cloudflare's DNS (images/address-caddy-cloudflare). It answers
// by https under the name the student gave it, gets the certificate for it
// by itself, and passes each request on to the search.
//
// What keeps it apart: no capability, no new privileges, a file system it
// can only read, but its volume with the certificate. Unlike the other two
// it is in this computer's own network (--network host): the search
// listens on 127.0.0.1 only, and behind a port that Podman forwards without
// root, Caddy would not see which computer asks. It opens port 443 alone.

// Address is its container as an app. Its image takes 90 MB on the disk.
var Address = App{Name: "address", Label: "an https address", Port: 443, Disk: 200}

// AddressContainer is the name of its container, and of the volume with
// its certificate.
const AddressContainer = "kingo-pod-address"

// labelAddress marks its container.
const labelAddress = "io.kp.address"

// labelAddressFiles holds the sum of the files Caddy read at its start:
// with other ones, its container is made anew.
const labelAddressFiles = "io.kp.address.files"

// addressImage is Caddy with the module for Cloudflare's DNS, by the digest
// of its index.
var addressImage = Image{Repo: "ghcr.io/skkgsb/kingo-pod-address-caddy-cloudflare", Tag: "2.11.9-kingo1",
	Digest: "sha256:0000000000000000000000000000000000000000000000000000000000000000"}

// addressSide is the address as a side container.
var addressSide = side{app: Address, name: AddressContainer, label: labelAddress, port: Address.Port, host: true, image: addressImage,
	download: "the web server for the address (%s, about 30 MB)"}

// AddressFiles makes the files Caddy reads, as the address is now, and
// returns their folder and the sum of what is in them; an error once there
// is no address any more.
type AddressFiles func() (dir, sum string, err error)

// addressLook says how the container of the address stands against files,
// and whether it was made with other ones.
func (m *Manager) addressLook(ctx context.Context, files AddressFiles) (is sideIs, others bool, err error) {
	dir, sum, err := files()
	if err != nil {
		return is, false, err
	}
	run := addressSide.runLine("--memory", "512m", "--cap-drop", "all", "--security-opt", "no-new-privileges",
		"--read-only", "--stop-timeout", Address.wait(), "-v", dir+":/etc/caddy:ro", "-v", AddressContainer+":/data",
		"--label", labelAddressFiles+"="+sum)
	is, err = m.sideLook(ctx, addressSide, run, nil)
	return is, is.now != nil && is.now.Labels[labelAddressFiles] != sum, err
}

// AddressShut stops the container of the address when it must not go on as
// it runs: with other files than these, as it may let in other networks, or
// without the search's container, whose port another program may have by
// now. It comes before the start of the search, which may take long or
// fail; AddressUp comes after it.
func (m *Manager) AddressShut(ctx context.Context, files AddressFiles) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	_, others, err := m.addressLook(ctx, files)
	if !others { // also without files to compare with
		if on, serr := m.SearchOn(ctx); serr != nil || on {
			return cmp.Or(err, serr)
		}
	}
	_, serr := m.AddressStop(ctx)
	return cmp.Or(err, serr)
}

// AddressUp starts the container of the address unless it runs with these
// files, and with again in any case: Caddy, which waits longer and longer
// between two tries for a certificate, then tries at once. Each start
// makes a container of its own, so that its log tells of this start alone
// (AddressTrouble); what Caddy has to keep is in the volume. It asks for the
// files under the lock of the apps, so that a start behind a kp search
// serve off finds none. It does not wait until the address answers: the first
// certificate takes a while.
func (m *Manager) AddressUp(ctx context.Context, files AddressFiles, again bool) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	is, _, err := m.addressLook(ctx, files)
	if err != nil || is.runs && !again {
		return err
	}
	is.replaced = is.there
	if err := m.sideClear(ctx, addressSide, is); err != nil {
		return err
	}
	return m.sideStart(ctx, addressSide, is)
}

// AddressRuns reports whether the container of the address runs as
// AddressUp would start it now.
func (m *Manager) AddressRuns(ctx context.Context, files AddressFiles) (bool, error) {
	is, _, err := m.addressLook(ctx, files)
	return is.runs, err
}

// AddressOn reports whether the container of the address runs, also one
// that AddressUp would make anew.
func (m *Manager) AddressOn(ctx context.Context) (bool, error) { return m.sideRuns(ctx, addressSide) }

// AddressStop stops the container of the address, when it runs.
func (m *Manager) AddressStop(ctx context.Context) (bool, error) { return m.sideStop(ctx, addressSide) }

// AddressRemove deletes the container of the address, and with data the
// volume with its certificate too.
func (m *Manager) AddressRemove(ctx context.Context, data bool) error {
	return m.sideRemove(ctx, addressSide, data)
}

// AddressTrouble is what Caddy wrote last into its log, since its start, of
// a certificate that did not come, or of why it ended; "" when nothing is
// wrong there. Caddy tries again by itself, at first after a minute.
func (m *Manager) AddressTrouble(ctx context.Context) string {
	var log bytes.Buffer
	if err := m.Podman.Run(ctx, nil, &log, &log, "logs", "--tail", "200", AddressContainer); err != nil {
		return ""
	}
	trouble := ""
	for line := range strings.Lines(log.String()) {
		if ended, ok := strings.CutPrefix(line, "Error: "); ok {
			trouble = strings.TrimSpace(ended)
			continue
		}
		var said struct{ Logger, Msg, Error string }
		if json.Unmarshal([]byte(line), &said) != nil || said.Logger != "tls.obtain" && said.Logger != "tls.renew" {
			continue
		}
		switch {
		case strings.HasSuffix(said.Msg, "ed successfully"): // "certificate obtained …", "certificate renewed …"
			trouble = ""
		case said.Msg == "could not get certificate from issuer":
			trouble = said.Error
		}
	}
	return trouble
}
