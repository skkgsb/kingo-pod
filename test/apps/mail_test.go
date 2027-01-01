//go:build apps

package apps_test

import (
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
)

// TestMailInPodman: Mail in a course of its own (part 6g), in a job of its
// own beside the others: a course's mailbox sends only to itself, an own
// one never. It takes about 100 seconds after the start, whatever else runs,
// because Mail leaves 15 seconds between two looks at a mailbox. That the
// other apps get their ways to the mail tables, TestAppsInPodman checks.
func TestMailInPodman(t *testing.T) {
	w := newWorld(t)
	dir := w.course("apps-2027", "mail")
	c := "apps-2027" + course.PreviewSuffix
	pg, mailBox := box(c, "postgres"), box(c, "mail")
	w.up(t, dir)
	sec, _ := apps.LoadSecrets(w.places.AppsSecrets(c))
	sql := func(q string) string {
		return w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-qAtc", q)
	}
	asAgent := func(q string) (string, error) {
		return w.podman("", "exec", "-e", "PGPASSWORD="+sec.Postgres.Agent, pg, "psql", "-h", "127.0.0.1", "-U", "agent", "-d", "classroom", "-qAtc", q)
	}
	// the schema, its owner the service's role, not kingo
	if owner := sql("SELECT nspowner::regrole FROM pg_namespace WHERE nspname = 'n8n_workshop_mail'"); owner != "n8n_workshop_mail_container" {
		t.Errorf("the schema belongs to %q", owner)
	}
	img, _ := apps.Course{From: "2.0.0"}.Image("mail")
	w.podmanOut(t, "run", "-d", "--name", "kp-test-smtp", "--network", "kingo-pod-"+c, "--entrypoint", "python3", img.Ref(), "-c", fakeSMTP)
	defer w.podman("", "rm", "-f", "-t", "0", "kp-test-smtp")
	account := func(own bool) {
		t.Helper()
		script := "mkdir -p /data/far/INBOX/cur /data/far/INBOX/new /data/far/INBOX/tmp /data/far/Sent/cur /data/far/Sent/new /data/far/Sent/tmp " +
			"/data/far/Drafts/cur /data/far/Drafts/new /data/far/Drafts/tmp /data/far/Archive/cur /data/far/Archive/new /data/far/Archive/tmp" +
			" && printf pw > /data/password && chmod 600 /data/password && cat > /data/config.tmp && mv /data/config.tmp /data/config.json"
		if out, err := w.podman(mailConfig(own), "exec", "-i", mailBox, "sh", "-c", script); err != nil {
			t.Fatalf("the account: %v %s", err, out)
		}
	}
	// propose and approve a row as n8n would; wait until the service moved it
	row := func(mode, to string) string {
		t.Helper()
		id := sql("INSERT INTO n8n_workshop_mail.outbox (mode, to_addrs, subject, body) VALUES ('" + mode + "', ARRAY['" + to + "'], 'Hello', 'A test') RETURNING id")
		sql("SELECT status FROM n8n_workshop_mail.approve(" + id + ", 'tester')")
		return id
	}
	// until asks q every 2 s for up to 90 s, until done takes its answer
	until := func(q string, done func(string) bool) (string, bool) {
		var got string
		for start := time.Now(); time.Since(start) < 90*time.Second; time.Sleep(2 * time.Second) {
			if got = sql(q); done(got) {
				return got, true
			}
		}
		return got, false
	}
	waitFor := func(id, want string) string {
		t.Helper()
		got, ok := until("SELECT status || ' ' || coalesce(error, '') FROM n8n_workshop_mail.outbox WHERE id = "+id,
			func(s string) bool { return strings.HasPrefix(s, want) })
		if !ok {
			logs, _ := w.podman("", "logs", "--tail", "30", mailBox)
			t.Errorf("outbox %s: %q, want %s. The service's log:\n%s", id, got, want, logs)
		}
		return got
	}

	// a course's mailbox: to its own plus address yes, to a stranger no
	account(false)
	if got := waitFor(row("send", "student+test@example.org"), "sent"); !strings.HasPrefix(got, "sent") {
		t.Logf("%s", got)
	}
	if got, _ := w.podman("", "exec", "kp-test-smtp", "cat", "/tmp/got.txt"); !strings.Contains(got, "TO student+test@example.org") {
		t.Errorf("the fake server got: %q", got)
	}
	if got := waitFor(row("send", "boss@example.com"), "failed"); !strings.Contains(got, "course mode: not an allowed address: boss@example.com") {
		t.Errorf("a stranger: %q", got)
	}
	if n, err := asAgent("SELECT count(*) FROM n8n_workshop_mail.outbox"); err != nil || n == "0" {
		t.Errorf("the agent reads a course's mail: %q %v", n, err)
	}

	// a person's own mailbox: it never sends; drafts wait for their switch
	account(true)
	upAt := sql("SELECT now()")
	if code, _, errOut := w.kingo(dir, "up"); code != 0 {
		t.Fatal(errOut)
	}
	if code, out, _ := w.kingo(dir, "mailbox", "status"); code != 0 || !strings.Contains(out, "student@example.org") {
		t.Errorf("kp mailbox status: %d %s", code, out)
	}
	// mbsync ran after this up, and later than its last error (Ubuntu
	// 26.04: images/mailbox-postgres-sync/Dockerfile)
	if _, ok := until("SELECT last_ok_at > '"+upAt+"' AND last_ok_at >= coalesce(last_error_at, '-infinity') FROM n8n_workshop_mail.sync_state",
		func(s string) bool { return s == "t" }); !ok {
		_, status, _ := w.kingo(dir, "mailbox", "status")
		t.Errorf("mbsync did not run without an error after kp up:\n%s", status)
	}
	// kp up names a sync that failed, and a good sync takes the error
	// away, so kp mailbox status no longer shows it (Frank, 20 Dec 2026)
	// (a sync of the service's own may come between: then once more)
	const notSync = "! Mail is running, but its mailbox does not sync: mbsync: a failure of the test. See more with: kp mailbox status"
	named := ""
	for try := 0; try < 3 && !strings.Contains(named, notSync); try++ {
		sql("UPDATE n8n_workshop_mail.sync_state SET last_run_at = now(), last_error = 'mbsync: a failure of the test', last_error_at = now()")
		var code int
		if code, _, named = w.kingo(dir, "up"); code != 0 {
			t.Fatal(named)
		}
	}
	if !strings.Contains(named, notSync) {
		t.Errorf("kp up after a failed sync: %s", named)
	}
	w.podmanOut(t, "exec", mailBox, "mailctl", "wake", "test")
	if _, ok := until("SELECT last_error IS NULL FROM n8n_workshop_mail.sync_state", func(s string) bool { return s == "t" }); !ok {
		_, status, _ := w.kingo(dir, "mailbox", "status")
		t.Errorf("the error stayed after a good sync:\n%s", status)
	}
	if _, status, _ := w.kingo(dir, "mailbox", "status"); strings.Contains(status, "Last error") {
		t.Errorf("kp mailbox status after a good sync:\n%s", status)
	}
	if got := waitFor(row("send", "student@example.org"), "failed"); !strings.Contains(got, "an own mailbox never sends") {
		t.Errorf("own, send: %q", got)
	}
	draft := row("draft", "boss@example.com")
	if got := waitFor(draft, "approved drafts are off"); !strings.HasPrefix(got, "approved drafts are off") {
		t.Logf("%s", got)
	}
	if out, err := asAgent("SELECT count(*) FROM n8n_workshop_mail.outbox"); err == nil || !strings.Contains(out, "permission denied") {
		t.Errorf("the agent reads an own mailbox: %q %v", out, err)
	}
	if code, out, _ := w.kingoIn(dir, "no\n", "mailbox", "drafts", "on"); code != 0 || !strings.Contains(out, "Nothing changed.") {
		t.Errorf("drafts on, no: %d %s", code, out)
	}
	if code, out, errOut := w.kingoIn(dir, "yes\n", "mailbox", "drafts", "on"); code != 0 || !strings.Contains(out, "Drafts are on now.") {
		t.Errorf("drafts on: %d %s %s", code, out, errOut)
	}
	waitFor(draft, "drafted")

	// kp mailbox forget: the own mailbox's mails leave classroom with the
	// note, and the agent reads the (empty) tables again (code review of
	// step 6)
	if got := sql("SELECT to_regclass('n8n_workshop_mail.own_mailbox') IS NOT NULL"); got != "t" {
		t.Errorf("no note of the own mailbox: %q", got)
	}
	if code, out, errOut := w.kingoIn(dir, "yes\n", "mailbox", "forget"); code != 0 || !strings.Contains(out, "kingo-pod forgot the account") {
		t.Fatalf("kp mailbox forget: %d %s %s", code, out, errOut)
	}
	if got := sql("SELECT (SELECT count(*) FROM n8n_workshop_mail.outbox) || ' ' || (to_regclass('n8n_workshop_mail.own_mailbox') IS NULL)"); got != "0 true" {
		t.Errorf("after kp mailbox forget: %q", got)
	}
	if n, err := asAgent("SELECT count(*) FROM n8n_workshop_mail.outbox"); err != nil || n != "0" {
		t.Errorf("the agent after kp mailbox forget: %q %v", n, err)
	}
	// mailctl says so, and ends with 1
	if _, out, _ := w.kingo(dir, "mailbox", "status"); !strings.Contains(out, "Not set up yet") {
		t.Errorf("kp mailbox status after forget: %s", out)
	}
}
