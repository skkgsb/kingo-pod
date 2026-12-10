#!/bin/sh
# kingo-pod's installer. Paste this line into a terminal:
#
#   curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
#
# A course comes after it, in a new terminal, with the line from your
# teacher: kp install <address>.
#
# --next installs the next kingo-pod before its release, to test it:
#
#   curl -fsSL …/install.sh | sh -s -- --next
#
# It puts kingo-pod (the command kp) into ~/.local/bin, checks it against the SHA-256 below, and
# starts `kp setup`, which asks a few questions. No admin password, and
# nothing outside your home folder. On Windows, run it in Ubuntu (WSL).
#
# scripts/stamp-install.sh writes the version and the sums of each release
# (scripts/release.sh): a release (until the first one, the newest
# pre-release) in the first block, a pre-release newer than it in the second
# (next). KINGO_INSTALL_FROM takes the files from elsewhere (the CI's own
# build); the sums below still decide.
set -eu

version="2.0.0-rc.21"
sha256_darwin_arm64="03c9f53233eaeaed1d00b969afd670e751adc91ade1604e45cc9d9ad16af9a4b"
sha256_darwin_amd64="accc19253e8914dabe837eb47dc92a59d18fad0b0c952768558f0b6744da3ee5"
sha256_linux_arm64="52a02b80449ca2f0f7ed30e5345fc8ab339d6416d8dd53425a8081257ae49d10"
sha256_linux_amd64="31774099768dfdf7a91e8e1bba4dde5dc48c5d2cd767b97ca04164a10e5e1ee1"
next=""
next_sha256_darwin_arm64=""
next_sha256_darwin_amd64=""
next_sha256_linux_arm64=""
next_sha256_linux_amd64=""

die() {
	printf 'kingo-pod installer: %s\n' "$*" >&2
	exit 1
}

sums=sha256
for arg in "$@"; do
	case $arg in
	--next)
		if [ -n "$next" ]; then
			version=$next
			sums=next_sha256
		else
			printf 'There is no kingo-pod before its release now, so this is the release.\n'
		fi
		;;
	-h | --help)
		printf 'The line installs kingo-pod (kp) into ~/.local/bin and starts kp setup.\n  sh -s -- --next     takes the next kingo-pod before its release\nA course comes after it, in a new terminal: kp install <address>\n'
		exit 0
		;;
	-*) die "it knows the switches --next and --help, not $arg; nothing was installed. Check the line and paste it again." ;;
	# the line of kingo-pod before 10 Dec 2026 took a course's address
	*) die "the line takes no course's address now; nothing was installed. Paste it without the address. Then open a new terminal and install your course there: kp install '$arg'" ;;
	esac
done

[ -n "$version" ] || die "this kingo-pod has no release yet; nothing was installed. Ask your teacher for the line to use."
# With sudo, kingo-pod's files in your home folder would belong to root, and
# kingo-pod would fail for you later.
[ "$(id -u)" != 0 ] || die "run the line without sudo: kingo-pod installs into your home folder and needs no admin password."

case "$(uname -s)" in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) die "kingo-pod runs on a Mac and on Linux (on Windows: in Ubuntu, WSL). This is $(uname -s)." ;;
esac
case "$(uname -m)" in
arm64 | aarch64) arch=arm64 ;;
x86_64 | amd64) arch=amd64 ;;
*) die "kingo-pod has no program for $(uname -m)." ;;
esac
# A terminal under Rosetta on a Mac with Apple silicon says x86_64.
if [ "$os" = darwin ] && [ "$arch" = amd64 ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then
	arch=arm64
fi
eval "want=\$${sums}_${os}_${arch}"
from=${KINGO_INSTALL_FROM:-https://github.com/skkgsb/kingo-pod/releases/download/v$version}

bin="$HOME/.local/bin"
# A folder made with sudo belongs to root, and kp cannot go there.
if ! mkdir -p "$bin" 2>/dev/null || [ ! -w "$bin" ]; then
	where=$bin
	[ -d "$bin" ] || where=$(dirname "$bin")
	if [ -d "$where" ] && [ "$(ls -ld "$where" | awk '{print $3}')" != "$(id -un)" ]; then
		die "kingo-pod cannot write into ~/.local/bin, because $where belongs to another user (often root, after a line run with sudo). Give your folder back to you with: sudo chown -R \"\$(id -un)\" ~/.local  and paste the line again."
	fi
	die "kingo-pod cannot write into ~/.local/bin, although it is yours. Allow it with: chmod u+w ~/.local ~/.local/bin  and paste the line again."
fi
tmp=$(mktemp "$bin/.kp-download.XXXXXX")
trap 'rm -f "$tmp"' EXIT
trap 'exit 1' INT TERM HUP

printf 'Getting kingo-pod %s …\n' "$version"
if command -v curl >/dev/null 2>&1; then
	curl -fsSL --retry 2 -o "$tmp" "$from/kp-$os-$arch" ||
		die "the download did not work, and nothing was installed. Check the internet connection, then paste the line again."
elif command -v wget >/dev/null 2>&1; then
	wget -q -O "$tmp" "$from/kp-$os-$arch" ||
		die "the download did not work, and nothing was installed. Check the internet connection, then paste the line again."
else
	die "kingo-pod needs curl or wget to download itself. On Ubuntu: sudo apt install curl"
fi
if command -v sha256sum >/dev/null 2>&1; then
	got=$(sha256sum "$tmp" | cut -d ' ' -f 1)
else
	got=$(shasum -a 256 "$tmp" | cut -d ' ' -f 1)
fi
[ "$got" = "$want" ] ||
	die "the download is not the kingo-pod $version it should be, so nothing was installed. Paste the line again; if you see this again, send this line to your teacher: SHA-256 $got"
chmod 755 "$tmp"
mv -f "$tmp" "$bin/kp"
trap - EXIT
printf '✓ kingo-pod %s is in ~/.local/bin.\n\n' "$version"

# kp setup asks in the terminal, also when this script came through a
# pipe (curl … | sh), whose input is the script itself.
if (exec </dev/tty) 2>/dev/null; then
	exec "$bin/kp" setup </dev/tty
fi
exec "$bin/kp" setup
