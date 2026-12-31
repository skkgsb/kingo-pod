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
mcp=http://127.0.0.1:3301/mcp
fail() {
	echo "FAIL: $*" >&2
	systemctl --user status $name.service --no-pager || true
	journalctl --user -u $name.service --no-pager | tail -40 || true
	podman ps -a || true
	podman logs --tail 30 $name || true
	exit 1
}
# ask <token> <question>: the HTTP status, and the answer in $answer
ask() {
	curl -s --max-time 30 -o /tmp/answer -w '%{http_code}' -X POST $mcp \
		-H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
		-H 'MCP-Protocol-Version: 2025-06-18' -H "Authorization: Bearer $1" \
		-d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"search\",\"arguments\":{\"query\":\"$2\"}}}" || true
}
# finds <token> <question> <mark> <seconds>: until the search finds it
finds() {
	for _ in $(seq 1 $(($4 / 3))); do
		if [ "$(ask "$1" "$2")" = 200 ] && grep -q "$3" /tmp/answer; then return 0; fi
		sleep 3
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
for _ in $(seq 1 20); do loginctl list-sessions --no-legend | grep -q "$(id -un)" && break; sleep 1; done
loginctl list-sessions | tee /dev/stderr | grep -q "$(id -un)" || fail "nobody is logged in"
sudo loginctl disable-linger "$(id -un)"
$kp share add kim ~/papers | tee /tmp/kim
token=$(sed -n 's/^  Token *//p' /tmp/kim)
[ ${#token} = 64 ] || fail "no token"
echo "::add-mask::$token"
[ "$(loginctl show-user "$(id -u)" -p Linger --value)" = yes ] || fail "kp did not turn on lingering"
finds "$token" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 120 || fail "kim finds nothing: $(cat /tmp/answer)"
ask "$token" "Where is the key of the bicycle cellar?" >/dev/null
! grep -q KINGO-BICYCLE-CELLAR /tmp/answer || fail "kim finds the folder that is not shared"
[ "$(ask "$(printf 0%.0s $(seq 64))" x)" = 401 ] || fail "another token is let in"
podman port $name | grep -qv '127\.0\.0\.1:3301' && fail "a port beside 127.0.0.1" || true
$kp share

step "a crash"
podman kill $name >/dev/null
finds "$token" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 150 || fail "the search did not come back after a crash"

step "a restart of the service leaves the container alone"
before=$(podman inspect -f '{{.State.StartedAt}}' $name)
systemctl --user restart $name.service
sleep 5
[ "$(podman inspect -f '{{.State.StartedAt}} {{.State.Running}}' $name)" = "$before true" ] || fail "the restart of the service ended the container"
finds "$token" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 30 || fail "no answer after the restart of the service"

step "a logout"
sudo systemctl stop somebody
sleep 20 # logind ends the programs of a user without a login after 10 s
[ "$(ask "$token" x)" = 200 ] || fail "the search ended with the login"

step "all of the user's programs end, and nobody logs in"
sudo systemctl stop "user@$(id -u)"
[ "$(ask "$token" x)" = 000 ] || fail "the search runs on"
sudo systemctl start "user@$(id -u)" # what lingering does when the computer starts
finds "$token" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 240 || fail "the search did not come back"

step "kp down leaves it, kp down --all stops it"
$kp down | tee /tmp/down
grep -q "goes on running, because you share it with kim" /tmp/down || fail "kp down says nothing of kim"
[ "$(ask "$token" x)" = 200 ] || fail "kp down stopped the search"
$kp down --all
sleep 70 # more than one look of the service
[ "$(ask "$token" x)" = 000 ] || fail "the service started it again after kp down --all"
$kp share on
finds "$token" "When is the colloquium on tidal mills?" KINGO-TIDAL-MILLS 60 || fail "no answer after kp share on"

step "a second person, and kim goes"
$kp share add park ~/rules >/tmp/park
second=$(sed -n 's/^  Token *//p' /tmp/park)
echo "::add-mask::$second"
finds "$second" "Where is the key of the bicycle cellar?" KINGO-BICYCLE-CELLAR 120 || fail "park finds nothing"
$kp share remove kim
sleep 3
[ "$(ask "$token" x)" = 401 ] || fail "kim's token still opens the search"
[ "$(ask "$second" x)" = 200 ] || fail "park is shut out too"

step "kp share off"
$kp share off
[ "$(ask "$second" x)" = 000 ] || fail "the search runs on after kp share off"
[ ! -e ~/.config/systemd/user/$name.service ] || fail "the service stays"
! systemctl --user is-active --quiet $name.service || fail "the service runs on"
[ -z "$(podman ps -aq --filter name=$name)" ] || fail "the container stays"
echo "PASS"
