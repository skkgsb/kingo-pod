#!/bin/bash
# The document search shared with a person (kp share), on a fresh Ubuntu
# with the real systemd and the real Podman, in the user's own home folder:
# test/apps/podman-setup.sh ran before it (job "share" in kingo2.yml).
# Never run it on a computer that you use: it stops all of the user's
# programs in the middle.
set -euo pipefail
[ "${CI:-}" = true ] || {
	echo "only for the CI: it stops all of the user's programs" >&2
	exit 1
}
cd "$(dirname "$0")/../.."
export XDG_RUNTIME_DIR="/run/user/$(id -u)"
name=kingo-pod-document-search
web=kingo-pod-address
mcp=http://127.0.0.1:3301/mcp
fail() {
	echo "FAIL: $*" >&2
	systemctl --user status $name.service --no-pager || true
	journalctl --user -u $name.service --no-pager | tail -40 || true
	podman ps -a || true
	podman logs --tail 30 $name || true
	podman logs --tail 30 $web || true
	sudo ss -ltnp 'sport = :443' || true
	exit 1
}
# ask <search key> <question>: the HTTP status, and the answer in /tmp/answer
ask() {
	curl -s --max-time 30 -o /tmp/answer -w '%{http_code}' -X POST $mcp \
		-H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
		-H 'MCP-Protocol-Version: 2025-06-18' -H "Authorization: Bearer $1" \
		-d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"search\",\"arguments\":{\"query\":\"$2\"}}}" || true
}
# finds <search key> <question> <mark> <seconds>: until the search finds it
finds() {
	for _ in $(seq 1 $(($4 / 3))); do
		if [ "$(ask "$1" "$2")" = 200 ] && grep -q "$3" /tmp/answer; then return 0; fi
		sleep 3
	done
	return 1
}
# says <search key> <status> <seconds>: until the search answers with it. The
# service may make the container anew just then, with other folders.
says() {
	for _ in $(seq 1 "$3"); do
		if [ "$(ask "$1" x)" = "$2" ]; then return 0; fi
		sleep 1
	done
	return 1
}
step() { echo "== $* ($(date +%T))"; }

step "kp share add"
mkdir -p ~/.local/bin ~/papers ~/rules
go build -o ~/.local/bin/kp ./cmd/kp
kp=~/.local/bin/kp
printf '# The colloquium\n\nThe colloquium on tidal mills is on 14 March in room B 204. KINGO-TIDAL-MILLS\n' >~/papers/colloquium.md
printf '# The house rules\n\nThe key of the bicycle cellar hangs behind the blue door. KINGO-BICYCLE-CELLAR\n' >~/rules/cellar.md
# as on a computer without kp: somebody is logged in, and nothing lingers
sudo systemd-run -q --unit=somebody -p User="$(id -un)" -p PAMName=login sleep 3000
# beside the session "manager" that Ubuntu 26.04 lists for the user's systemd
logged_in() { loginctl list-sessions --no-legend | grep "$(id -un)" | grep -qv manager; }
for _ in $(seq 1 20); do logged_in && break; sleep 1; done
loginctl list-sessions
logged_in || fail "nobody is logged in"
sudo loginctl disable-linger "$(id -un)"
$kp share add kim ~/papers | tee /tmp/kim
kim=$(sed -n 's/^  Search key  *//p' /tmp/kim)
[ ${#kim} = 64 ] || fail "no search key"
echo "::add-mask::$kim"
[ "$(loginctl show-user "$(id -u)" -p Linger --value)" = yes ] || fail "kp did not turn on lingering"
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 120 || fail "kim finds nothing: $(cat /tmp/answer)"
ask "$kim" "Where is the key of the bicycle cellar?" >/dev/null
! grep -q KINGO-BICYCLE-CELLAR /tmp/answer || fail "kim finds the folder that is not shared"
[ "$(ask "$(printf 0%.0s $(seq 64))" x)" = 401 ] || fail "another key is let in"
podman port $name | grep -qv '127\.0\.0\.1:3301' && fail "a port beside 127.0.0.1" || true
$kp share

# The name is made up, so Let's Encrypt gives no certificate for it: Caddy
# makes one itself (issuer = "internal"), and this computer trusts its root.
# A stand-in for Cloudflare answers what kp asks about the token.
step "an address for other computers"
at=search.example.org
mine=$(hostname -I | tr ' ' '\n' | grep -m1 -E '^[0-9]+\.')
token=abcdefghijklmnopqrstuvwxyz0123456789_-AB # looks like one of Cloudflare's, and is none
cat >/tmp/cloudflare.py <<EOF
import http.server, json
class Cloudflare(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.headers["Authorization"] != "Bearer $token":
            self.say(403, {"errors": [{"code": 9109, "message": "Invalid access token"}]})
        else:
            self.say(200, {"result": [{"id": "z1"}] if self.path == "/zones?name=example.org" else []})
    def do_DELETE(self):
        self.say(404, {"errors": [{"code": 81044, "message": "Record does not exist."}]})
    def say(self, status, what):
        self.send_response(status)
        self.end_headers()
        self.wfile.write(json.dumps(what).encode())
http.server.HTTPServer(("127.0.0.1", 18443), Cloudflare).serve_forever()
EOF
python3 /tmp/cloudflare.py 2>/dev/null &
export KINGO_CLOUDFLARE_URL=http://127.0.0.1:18443
address() { $kp share address $at "$@" 2>&1 | tee /tmp/address; }
# only root may open port 443 at first: kp says the line that changes it
if echo $token | address; then fail "an address without port 443"; fi
line=$(sed -n 's/^  \(echo .*sysctl --system\)$/\1/p' /tmp/address)
[ -n "$line" ] || fail "kp does not say how to open port 443"
eval "$line" >/dev/null
# On some machines with Ubuntu 24.04, a proxy of GitHub's holds the port
# (egress-outbound-proxy.service at 127.0.0.2, seen 1 Jan 2027). There kp has
# to refuse, and the other machines test the address; with 26.04 none has it.
with_address=yes
if sudo ss -ltnpH 'sport = :443' | tee /tmp/443 | grep .; then
	with_address=
	grep -q outbound-proxy /tmp/443 && grep -q 'VERSION_ID="24.04"' /etc/os-release || fail "another program holds port 443 on this machine"
	echo "::warning::GitHub's own proxy holds port 443 on this machine: the steps with the address are left out"
	if echo $token | address; then fail "an address at a port that another program holds"; fi
	grep -q "needs port 443, which another program on this computer holds" /tmp/address || fail "kp does not say that port 443 is taken"
	! grep -q '^\[address\]' ~/.config/kingo-pod/share.toml || fail "kp kept an address that it refused"
fi

if [ $with_address ]; then
if echo "x$token" | address; then fail "an address with a token that Cloudflare refuses"; fi
grep -q "does not open the DNS of $at (Cloudflare: Invalid access token)" /tmp/address || fail "kp does not say what Cloudflare said"
image=$(tr -d '\n' <internal/apps/address.go | sed -n 's/.*addressImage = Image{Repo: "\([^"]*\)", Tag: "[^"]*",[[:space:]]*Digest: "\([^"]*\)".*/\1@\2/p')
podman run --rm --network none -v $web:/data "$image" sh -c '
	caddy reverse-proxy --from https://made.up:8443 --to 127.0.0.1:1 --internal-certs >/dev/null 2>&1 &
	root=/data/caddy/pki/authorities/local/root.crt
	for _ in $(seq 50); do [ -s $root ] && break; sleep 0.2; done
	cat $root' >/tmp/root.crt
cat /etc/ssl/certs/ca-certificates.crt /tmp/root.crt >/tmp/roots.pem
export SSL_CERT_FILE=/tmp/roots.pem # for kp and for curl
printf '\n[address]\nname = "%s"\nissuer = "internal"\n' $at >>~/.config/kingo-pod/share.toml
echo $token | address || fail "no address"
grep -q "✓ The document search has an address for other computers: https://$at" /tmp/address || fail "kp does not name the address"
grep -q "^! $at does not lead to any computer yet.* and the address $mine," /tmp/address || fail "kp does not say where the name has to lead"
echo "$mine $at" | sudo tee -a /etc/hosts
echo | address --from "$mine" || fail "no address for this computer alone"
! grep -q '^!' /tmp/address || fail "kp finds something wrong"
mcp=https://$at/mcp # from here on, everything is asked there
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 30 || fail "kim finds nothing at the address"
[ "$(ask "$(printf 0%.0s $(seq 64))" x)" = 401 ] || fail "another key is let in at the address"
$kp share | tee /tmp/list
grep -q "Address: https://$at" /tmp/list && ! grep -q '^!' /tmp/list || fail "kp share finds something wrong"
ss -ltnH 'sport = :80 or sport = :2019' | grep . && fail "Caddy opens another port" || true

step "a colleague's kingo-pod takes the address"
mkdir /tmp/colleague
colleague() { env -i HOME=/tmp/colleague PATH="$PATH" LANG=C.UTF-8 SSL_CERT_FILE=$SSL_CERT_FILE "$kp" "$@"; }
colleague projects new /tmp/colleague/work </dev/null
echo "$kim" | colleague projects search add https://$at /tmp/colleague/work 2>&1 | tee /tmp/colleague.txt
grep -q "ask the document search at https://$at from their next start" /tmp/colleague.txt || fail "the colleague's kp does not take it"

step "only computers of a network"
echo | address --from 192.0.2.0/24
[ "$(ask "$kim" x)" = 403 ] || fail "a computer of another network gets in"
echo | address --from all
[ "$(ask "$kim" x)" = 200 ] || fail "not every computer gets in"

step "a crash of the web server"
podman kill $web >/dev/null
[ "$(ask "$kim" x)" = 000 ] || fail "the address answers without its web server"
says "$kim" 200 90 || fail "the address did not come back after a crash"
fi # with_address

step "a crash"
podman kill $name >/dev/null
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 150 || fail "the search did not come back after a crash"

step "a restart of the service leaves the container alone"
before=$(podman inspect -f '{{.State.StartedAt}}' $name)
systemctl --user restart $name.service
sleep 5
[ "$(podman inspect -f '{{.State.StartedAt}} {{.State.Running}}' $name)" = "$before true" ] || fail "the restart of the service ended the container"
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 30 || fail "no answer after the restart of the service"

step "a logout"
sudo systemctl stop somebody
sleep 20 # logind ends the programs of a user without a login after 10 s
[ "$(ask "$kim" x)" = 200 ] || fail "the search ended with the login"

step "all of the user's programs end, and nobody logs in"
sudo systemctl stop "user@$(id -u)"
[ "$(ask "$kim" x)" = 000 ] || fail "the search runs on"
sudo systemctl start "user@$(id -u)" # what lingering does when the computer starts
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 240 || fail "the search did not come back"

step "kp down leaves it, kp down --all stops it"
$kp down | tee /tmp/down
grep -q "goes on running, because you share it with kim" /tmp/down || fail "kp down says nothing of kim"
[ "$(ask "$kim" x)" = 200 ] || fail "kp down stopped the search"
$kp down --all
sleep 70 # more than one look of the service
[ "$(ask "$kim" x)" = 000 ] || fail "the service started it again after kp down --all"
if [ $with_address ]; then # which starts the search and the service too
	echo | address || fail "no address after kp down --all"
	systemctl --user is-active --quiet $name.service || fail "the service does not run after kp share address"
else
	$kp share on
fi
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 60 || fail "no answer after kp down --all"

step "a second person, and kim goes"
$kp share add park ~/rules >/tmp/park
park=$(sed -n 's/^  Search key  *//p' /tmp/park)
echo "::add-mask::$park"
finds "$park" "Where is the key of the bicycle cellar?" KINGO-BICYCLE-CELLAR 120 || fail "park finds nothing"
$kp share remove kim
says "$kim" 401 60 || fail "kim's key still opens the search"
says "$park" 200 60 || fail "park is shut out too"

step "kp share off, and on again: nothing is read anew"
$kp share off
[ "$(ask "$park" x)" = 000 ] || fail "the search runs on after kp share off"
[ ! -e ~/.config/systemd/user/$name.service ] || fail "the service stays"
! systemctl --user is-active --quiet $name.service || fail "the service runs on"
chmod 000 ~/rules # what the search noted must do
$kp share on
finds "$park" "Where is the key of the bicycle cellar?" KINGO-BICYCLE-CELLAR 60 || fail "kp share off lost what the search had read"
chmod 755 ~/rules

if [ $with_address ]; then
step "the address goes, the search stays"
$kp share address off | tee /tmp/off
grep -q "sudo rm /etc/sysctl.d/90-kingo-pod.conf && sudo sysctl net.ipv4.ip_unprivileged_port_start=1024" /tmp/off || fail "kp does not say how to close the ports again"
[ "$(ask "$park" x)" = 000 ] || fail "the address still answers"
[ -z "$(podman ps -aq --filter name=$web)" ] || fail "the web server stays"
! podman volume exists $web || fail "the certificate stays"
[ ! -e ~/.config/kingo-pod/share-address ] || fail "the key for the DNS stays"
mcp=http://127.0.0.1:3301/mcp
[ "$(ask "$park" x)" = 200 ] || fail "the search went with its address"
fi # with_address

step "nobody is left"
$kp share remove park
[ "$(ask "$park" x)" = 000 ] || fail "the search runs on for nobody"
[ -z "$(podman ps -aq --filter name=$name)" ] || fail "the container stays"
! podman volume exists $name || fail "what the search noted stays"
[ ! -e ~/.config/systemd/user/$name.service ] || fail "the service stays"
echo "PASS"
