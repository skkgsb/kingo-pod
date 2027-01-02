#!/bin/bash
# The document search for other people (kp search serve), on a fresh Ubuntu
# with the real systemd and the real Podman, in the user's own home folder:
# test/apps/podman-setup.sh ran before it (job "serve" in kingo2.yml).
# Never run it on a computer that you use: it stops all of the user's
# programs in the middle.
#
# It runs in a network of its own, and so does the user's systemd, which
# starts the service: a network without a way out, in which no program holds a
# port. On more and more of GitHub's machines, a proxy of GitHub's holds port
# 443 (egress-outbound-proxy.service, seen from 1 Jan 2027 on).
set -euo pipefail
[ "${CI:-}" = true ] || {
	echo "only for the CI: it stops all of the user's programs" >&2
	exit 1
}
cd "$(dirname "$0")/../.."
export XDG_RUNTIME_DIR="/run/user/$(id -u)"
kp=~/.local/bin/kp
mine=10.77.0.2 # this computer's address in that network
# pinned <variable> <file>: the image that kp takes
pinned() {
	tr -d '\n' <"internal/apps/$2" | sed -n 's/.*'"$1"' = Image{Repo: "\([^"]*\)", Tag: "[^"]*",[[:space:]]*Digest: "\([^"]*\)".*/\1@\2/p'
}
if [ "${1:-}" != inside ]; then
	mkdir -p ~/.local/bin
	go build -o $kp ./cmd/kp
	image=$(pinned searchImage search.go)
	podman image exists "$image" || podman pull -q "$image"
	sudo ip netns add kp
	sudo ip -n kp link set lo up
	sudo ip -n kp link add card type dummy # as a network card with its cable in
	sudo ip -n kp address add $mine/24 dev card
	sudo ip -n kp link set card up
	sudo ip -n kp route add default via 10.77.0.1
	sudo mkdir -p /etc/systemd/system/user@.service.d
	printf '[Service]\nNetworkNamespacePath=/run/netns/kp\nPrivateMounts=no\n' | sudo tee /etc/systemd/system/user@.service.d/network.conf
	sudo systemctl daemon-reload
	sudo systemctl restart "user@$(id -u)"
	exec sudo nsenter --net=/run/netns/kp sudo -u "$(id -un)" env CI=true HOME="$HOME" PATH="$PATH" "$PWD/test/serve/run.sh" inside
fi
name=kingo-pod-document-search
web=kingo-pod-address
service=kingo-pod.service
mcp=http://127.0.0.1:3301/mcp
fail() {
	echo "FAIL: $*" >&2
	systemctl --user status $service --no-pager || true
	journalctl --user -u $service --no-pager | tail -40 || true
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
# key_in <file>: the first search key in what kp wrote there
key_in() { grep -oE '\b[0-9a-f]{64}\b' "$1" | head -1; }

step "kp search serve add"
mkdir -p ~/papers ~/rules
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
$kp search serve add ~/papers kim | tee /tmp/kim
kim=$(key_in /tmp/kim)
[ -n "$kim" ] || fail "no search key"
echo "::add-mask::$kim"
[ "$(loginctl show-user "$(id -u)" -p Linger --value)" = yes ] || fail "kp did not turn on lingering"
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 120 || fail "kim finds nothing: $(cat /tmp/answer)"
ask "$kim" "Where is the key of the bicycle cellar?" >/dev/null
! grep -q KINGO-BICYCLE-CELLAR /tmp/answer || fail "kim finds a folder that is not on the list"
[ "$(ask "$(printf 0%.0s $(seq 64))" x)" = 401 ] || fail "another key is let in"
podman port $name | grep -qv '127\.0\.0\.1:3301' && fail "a port beside 127.0.0.1" || true
$kp search serve

# The name is made up, so Let's Encrypt gives no certificate for it: Caddy
# makes one itself (issuer = "internal"), and this computer trusts its root.
# A stand-in for Cloudflare answers what kp asks about the token.
step "an address for other computers"
at=search.example.org
token=abcdefghijklmnopqrstuvwxyz0123456789_-AB # looks like one of Cloudflare's, and is none
cat >/tmp/cloudflare.py <<EOF
import http.server, json
class Cloudflare(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.headers["Authorization"] != "Bearer $token":
            self.say(403, {"errors": [{"code": 9109, "message": "Invalid access token"}]})
        else:
            self.say(200, {"result": [{"id": "z1"}] if self.path == "/api.cloudflare.com/client/v4/zones?name=example.org" else []})
    def do_DELETE(self):
        self.say(404, {"errors": [{"code": 81044, "message": "Record does not exist."}]})
    def say(self, status, what):
        self.send_response(status)
        self.end_headers()
        self.wfile.write(json.dumps(what).encode())
http.server.HTTPServer(("127.0.0.1", 18443), Cloudflare).serve_forever()
EOF
python3 /tmp/cloudflare.py 2>/dev/null &
list=~/.config/kingo-pod/search-serve.toml
address() { KINGO_PROVIDER_URL=http://127.0.0.1:18443 $kp search serve on $at "$@" 2>&1 | tee /tmp/address; }
# only root may open port 443 at first: kp says the line that changes it
if echo $token | address; then fail "an address without port 443"; fi
line=$(sed -n 's/^  \(echo .*sysctl --system\)$/\1/p' /tmp/address)
[ -n "$line" ] || fail "kp does not say how to open port 443"
eval "$line" >/dev/null
python3 -c 'import socket, time; s = socket.create_server(("127.0.0.2", 443)); time.sleep(99)' & # as another web server
other=$!
for _ in $(seq 50); do ss -ltnH 'sport = :443' | grep -q . && break; sleep 0.1; done
if echo $token | address; then fail "an address at a port that another program holds"; fi
grep -q "port 443, which an https address needs, is taken by another program" /tmp/address || fail "kp does not say that port 443 is taken"
kill $other
if echo "x$token" | address; then fail "an address with a token that Cloudflare refuses"; fi
grep -q "does not open the DNS of $at (Cloudflare: Invalid access token)" /tmp/address || fail "kp does not say what Cloudflare said"
grep -q '^on = true' $list || fail "no list of kp search serve"
! grep -q '^\[address\]' $list || fail "kp kept an address that it refused"
podman run --rm --network none -v $web:/data "$(pinned addressImage address.go)" sh -c '
	caddy reverse-proxy --from https://made.up:8443 --to 127.0.0.1:1 --internal-certs >/dev/null 2>&1 &
	root=/data/caddy/pki/authorities/local/root.crt
	for _ in $(seq 50); do [ -s $root ] && break; sleep 0.2; done
	cat $root' >/tmp/root.crt
cat /etc/ssl/certs/ca-certificates.crt /tmp/root.crt >/tmp/roots.pem
export SSL_CERT_FILE=/tmp/roots.pem # for kp and for curl
printf '\n[address]\nname = "%s"\nissuer = "internal"\n' $at >>$list
echo $token | address || fail "no address"
grep -q "✓ This computer answers at $at now" /tmp/address || fail "kp does not name the address"
grep -q "^! $at does not lead to any computer yet.* and the address $mine," /tmp/address || fail "kp does not say where the name has to lead"
echo "$mine $at" | sudo tee -a /etc/hosts
echo | address --from "$mine" || fail "no address for this computer alone"
! grep -q '^!' /tmp/address || fail "kp finds something wrong"
mcp=https://$at/mcp # from here on, everything is asked there
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 30 || fail "kim finds nothing at the address"
[ "$(ask "$(printf 0%.0s $(seq 64))" x)" = 401 ] || fail "another key is let in at the address"
$kp search serve | tee /tmp/list
grep -q "^Others search here, at $at, from $mine/32 only:" /tmp/list && ! grep -q '^!' /tmp/list || fail "kp search serve finds something wrong"
ss -ltnH 'sport = :80 or sport = :2019' | grep . && fail "Caddy opens another port" || true

step "the kingo-pod of a colleague takes the line of the message"
$kp search serve show kim >/tmp/message
line=$(sed -n 's/^    1\. In your project, type:  kp //p' /tmp/message)
[ "$line" = "search add $at/papers" ] && [ "$(key_in /tmp/message)" = "$kim" ] || fail "the message: $(cat /tmp/message)"
mkdir /tmp/colleague
colleague() { (cd /tmp/colleague/work 2>/dev/null || cd /tmp/colleague; exec env -i HOME=/tmp/colleague PATH="$PATH" LANG=C.UTF-8 SSL_CERT_FILE=$SSL_CERT_FILE "$kp" "$@"); }
colleague projects new /tmp/colleague/work </dev/null
echo "$kim" | colleague $line 2>&1 | tee /tmp/colleague.txt
grep -q "✓ The agents of work search $at/papers from their next start. $at does the searching." /tmp/colleague.txt || fail "the colleague's kp does not take it"
if colleague search add $at/rules >/tmp/colleague.txt 2>&1; then fail "the colleague gets a folder that is not theirs"; fi
grep -q "your search key opens no folder rules at $at. It opens papers." /tmp/colleague.txt || fail "the colleague's kp does not say what the key opens: $(cat /tmp/colleague.txt)"
colleague search </dev/null | tee /tmp/colleague.txt
grep -q "^  $at/papers   1 document\$" /tmp/colleague.txt || fail "the colleague's list does not say how far the search is"

step "a second folder for kim, and an address that names one of them"
$kp search serve add ~/rules kim | tee /tmp/list
[ -z "$(key_in /tmp/list)" ] && grep -q "The search key of kim stays the same" /tmp/list || fail "kim got another key"
finds "$kim" "Where is the key of the bicycle cellar?" KINGO-BICYCLE-CELLAR 120 || fail "kim does not find the second folder"
mcp=https://$at/mcp?folder=papers
[ "$(ask "$kim" "Where is the key of the bicycle cellar?")" = 200 ] && ! grep -q KINGO-BICYCLE-CELLAR /tmp/answer || fail "the address that names one folder searches the other too"
mcp=https://$at/mcp
$kp search serve remove rules kim
for _ in $(seq 60); do [ "$(ask "$kim" "Where is the key of the bicycle cellar?")" = 200 ] && ! grep -q KINGO-BICYCLE-CELLAR /tmp/answer && break; sleep 1; done
! grep -q KINGO-BICYCLE-CELLAR /tmp/answer || fail "kim still finds the folder that was taken away"

step "only computers of a network, and the web server goes on"
before=$(podman inspect -f '{{.Id}} {{.State.StartedAt}}' $web)
echo | address --from 192.0.2.0/24
[ "$(ask "$kim" x)" = 403 ] || fail "a computer of another network gets in"
# nor does one that gives itself the address of this computer, or asks for no more than the health
for more in "-H Kingo-Pod-Client:127.0.0.1" "-H Kingo-Pod-Client:192.0.2.7" ""; do
	[ "$(curl -s -o /dev/null -w '%{http_code}' $more "https://$at/health")" = 403 ] || fail "a computer of another network gets in with: $more"
done
$kp search serve on --from all
[ "$(ask "$kim" x)" = 200 ] || fail "not every computer gets in"
[ "$(podman inspect -f '{{.Id}} {{.State.StartedAt}}' $web)" = "$before" ] || fail "other networks took another web server"

step "another program takes the port of the search: the web server asks it nothing"
line=~/.local/state/kingo-pod/search/line # where the web server asks the search
[ "$(stat -c %a $line)" = 700 ] && [ -S $line/search.sock ] || fail "not only this user can reach the search there: $(ls -la $line)"
systemctl --user stop $service # which would start the search again in between
podman kill $name >/dev/null
for _ in $(seq 50); do ss -ltnH 'sport = :3301' | grep -q . || break; sleep 0.1; done
mkdir /tmp/other
python3 -u -m http.server 3301 --bind 127.0.0.1 --directory /tmp/other >/tmp/other.log 2>&1 &
other=$!
for _ in $(seq 50); do ss -ltnH 'sport = :3301' | grep -q . && break; sleep 0.1; done
if $kp search serve on >/tmp/address 2>&1; then fail "the search starts at a port that another program holds"; fi
grep -q "port 3301, which the document search needs, is taken by another program" /tmp/address || fail "kp does not say that port 3301 is taken: $(cat /tmp/address)"
[ "$(ask "$kim" x)" = 502 ] || fail "without the search, the web server does not answer 502"
! grep HTTP/1 /tmp/other.log || fail "another program got a request"
[ "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:3301/)" = 200 ] && grep -q HTTP/1 /tmp/other.log || fail "the other program does not log its requests"
podman logs $web 2>&1 | grep -q "$kim" && fail "the web server logs a search key" || true
kill $other
$kp search serve on || fail "no start with the port free again"
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 60 || fail "no answer with the port free again"

sudo systemctl stop somebody # from here on, nobody is logged in
out=$SECONDS

step "a crash"
podman kill $name $web >/dev/null
[ "$(ask "$kim" x)" = 000 ] || fail "something answers without the containers"
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 150 || fail "the search did not come back after a crash"

step "a restart of the service leaves the container alone"
before=$(podman inspect -f '{{.State.StartedAt}}' $name)
systemctl --user restart $service
sleep 5
[ "$(podman inspect -f '{{.State.StartedAt}} {{.State.Running}}' $name)" = "$before true" ] || fail "the restart of the service ended the container"
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 30 || fail "no answer after the restart of the service"

step "a logout"
while [ $((SECONDS - out)) -lt 20 ]; do sleep 1; done # logind ends the programs of a user without a login after 10 s
[ "$(ask "$kim" x)" = 200 ] || fail "the search ended with the login"

step "all of the user's programs end, and nobody logs in"
sudo systemctl stop "user@$(id -u)"
[ "$(ask "$kim" x)" = 000 ] || fail "the search runs on"
sudo systemctl start "user@$(id -u)" # what lingering does when the computer starts
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 240 || fail "the search did not come back"
journalctl --user -u $service -t kp --no-pager | tail -4 # what the first looks found

step "kp down leaves it, kp down --all stops it"
$kp down | tee /tmp/down
grep -q "goes on running, because others search here: kim" /tmp/down || fail "kp down says nothing of kim"
[ "$(ask "$kim" x)" = 200 ] || fail "kp down stopped the search"
$kp down --all
! systemctl --user is-active --quiet $service || fail "the service runs on after kp down --all, and starts it again"
[ "$(ask "$kim" x)" = 000 ] || fail "the search runs on after kp down --all"
$kp search serve on || fail "no start after kp down --all" # the search, its address and the service
systemctl --user is-active --quiet $service || fail "the service does not run after kp search serve on"
finds "$kim" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 60 || fail "no answer after kp down --all"

step "a second person, and kim goes"
$kp search serve add ~/rules park >/tmp/park
park=$(key_in /tmp/park)
echo "::add-mask::$park"
finds "$park" "Where is the key of the bicycle cellar?" KINGO-BICYCLE-CELLAR 120 || fail "park finds nothing"
$kp search serve remove kim
says "$kim" 401 60 || fail "kim's key still opens the search"
says "$park" 200 60 || fail "park is shut out too"

# off: the service ends after the look it is at, and stays off
off() {
	! systemctl --user is-enabled --quiet $service || fail "the service comes back with the next start of the computer"
	for _ in $(seq 1 60); do
		if [ "$(systemctl --user show -P ActiveState $service)" = inactive ]; then return 0; fi
		sleep 1
	done
	fail "the service runs on"
}
step "kp search serve off, and on again: nothing is read anew"
$kp search serve off
[ "$(ask "$park" x)" = 000 ] || fail "the search runs on after kp search serve off"
off
chmod 000 ~/rules # what the search noted must do
$kp search serve on
finds "$park" "Where is the key of the bicycle cellar?" KINGO-BICYCLE-CELLAR 60 || fail "kp search serve off lost what the search had read"
chmod 755 ~/rules

step "the address goes, the search stays"
$kp search serve remove $at | tee /tmp/off
grep -q "sudo rm /etc/sysctl.d/90-kingo-pod.conf && sudo sysctl net.ipv4.ip_unprivileged_port_start=1024" /tmp/off || fail "kp does not say how to close the ports again"
[ "$(ask "$park" x)" = 000 ] || fail "the address still answers"
[ -z "$(podman ps -aq --filter name=$web)" ] || fail "the web server stays"
! podman volume exists $web || fail "the certificate stays"
[ ! -e ~/.config/kingo-pod/search-address ] || fail "the key for the DNS stays"
mcp=http://127.0.0.1:3301/mcp
[ "$(ask "$park" x)" = 200 ] || fail "the search went with its address"

step "nobody is left"
$kp search serve remove park
[ "$(ask "$park" x)" = 000 ] || fail "the search runs on for nobody"
[ -z "$(podman ps -aq --filter name=$name)" ] || fail "the container stays"
! podman volume exists $name || fail "what the search noted stays"
off
echo "PASS"
