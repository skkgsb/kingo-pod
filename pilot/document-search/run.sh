#!/bin/bash
# The pilot of "Document search": does hybrid search find the right pages in
# real documents? It reads a folder with Docling, searches it with qmd, asks
# the questions in questions.txt and writes a report.
#
#   ./run.sh <folder with documents>
#
# Everything stays on this computer. The containers get the internet only to
# fetch their models, before they see a document; the ones that read the
# documents have no network, and the folder is mounted read-only.
#
#   CPU=1 ./run.sh …      without the graphics card
#   OCR=easyocr ./run.sh …  the other program for scanned pages (rapidocr)
#   ALL=1 ./run.sh …      also a folder with more than 200 files
# It runs on Linux and on a Mac (with its bash 3.2, in Podman's machine).
set -euo pipefail
PATH=$PATH:/opt/podman/bin:/opt/homebrew/bin:/usr/local/bin

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
work=$here/work
questions=$here/questions.txt
mac=
[ "$(uname)" != Darwin ] || mac=1
ocr=${OCR:-rapidocr}
docling_cpu=quay.io/docling-project/docling-serve-cpu:v1.43.0@sha256:1e16b2a58b0c54aece1b2fbed1f6fa6c9934d6b35222fd4678dd4f92aaecb731
docling_gpu=quay.io/docling-project/docling-serve-cu13:v1.43.0@sha256:60e967bb55bd046744fdeae6a6115215751f24ee69ac2f169c5cba121cd9a3c2
search=localhost/document-search-pilot:qmd-2.9.0

say() { printf '\n%s\n' "$*"; }
die() { printf '\n%s\n' "$*" >&2; exit 1; }

[ $# -eq 1 ] || die "Usage: ./run.sh <folder with documents>"
[ -d "$1" ] || die "There is no folder $1"
docs=$(cd "$1" && pwd -P)
case $ocr in rapidocr | easyocr) ;; *) die "OCR is rapidocr or easyocr, not $ocr" ;; esac
if ! command -v podman >/dev/null; then
	[ -z "$mac" ] || die "Podman is missing. kp up installs it, or podman.io."
	die "Podman is missing. Install it with: sudo apt install -y podman"
fi
if ! room=$(podman info --format '{{.Host.MemTotal}} {{.Store.GraphRootAllocated}} {{.Store.GraphRootUsed}}' 2>/dev/null); then
	why=$(podman info 2>&1 >/dev/null | tail -1) || true
	[ -z "$mac" ] || die "Podman's machine does not run. Start it with: podman machine start
$why"
	die "Podman does not work: $why"
fi

files=$(cd "$docs" && find . -type f -not -path '*/.*' | wc -l | tr -d ' ')
[ "$files" -gt 0 ] || die "The folder $docs holds no files."
if [ "$files" -gt 200 ] && [ -z "${ALL:-}" ]; then
	die "The folder $docs holds $files files. The pilot is meant for 20 to 50 of them: copy some into a folder of their own. To read all anyway: ALL=1 ./run.sh …"
fi

if [ ! -f "$questions" ]; then
	cp "$here/questions.example.txt" "$questions"
	die "Now write about ten real questions into $questions
and run the same line again. The file says how."
fi
grep -Eqv '^[[:space:]]*(#.*)?$' "$questions" || die "Write about ten real questions into $questions, then run the same line again."

# The graphics card, through the devices that NVIDIA's toolkit describes (CDI)
device=()
image=$docling_cpu
if [ -z "${CPU:-}" ] && command -v nvidia-smi >/dev/null; then
	nvidia-smi >/dev/null 2>&1 || die "The graphics card does not answer: $(nvidia-smi 2>&1 | head -1)
After an update of its driver, this computer needs a restart. To go on without the graphics card: CPU=1 ./run.sh …"
	if ! ls /etc/cdi/nvidia*.yaml /var/run/cdi/nvidia*.yaml >/dev/null 2>&1; then
		die "Podman cannot use the graphics card yet. README.md, \"The graphics card\", has the line that changes that. To go on without it: CPU=1 ./run.sh …"
	fi
	device=(--device nvidia.com/gpu=all)
	image=$docling_gpu
fi
if [ ${#device[@]} -gt 0 ]; then say "With the graphics card: $(nvidia-smi --query-gpu=name --format=csv,noheader | head -1)"; else say "Without a graphics card"; fi

# a sleeping Mac stops the run in the middle
[ -z "$mac" ] || caffeinate -i -w $$ &

mkdir -p "$work/text"
# root in these containers is you, outside (rootless Podman)
box=(podman run --rm --user 0:0 --security-opt no-new-privileges)
[ ${#device[@]} -eq 0 ] || box+=("${device[@]}")
reader=("${box[@]}" --shm-size 1g -v document-search-pilot-docling:/opt/app-root/src/.cache:z -e HOME=/opt/app-root/src
	--mount "type=bind,src=$here/read.py,dst=/pilot/read.py,ro=true" --mount "type=bind,src=$work,dst=/work")
# qmd's database in a volume: on a Mac, a shared folder is no place for one
finder=("${box[@]}" -v document-search-pilot-qmd:/index:z --mount "type=bind,src=$work,dst=/work")

read -r memory disk used <<<"$room"
if [ "$memory" -lt 5500000000 ]; then
	say "! Podman has $((memory / 1000000000)) GB of memory. The pilot wants 6, so it may stop halfway.${mac:+ To give it more, run kp apps and choose Give the apps more memory.}"
fi
if [ $((disk - used)) -lt 15000000000 ]; then
	say "! Podman has $(((disk - used) / 1000000000)) GB of disk left. The first time, the pilot wants about 15${device:+, and with the graphics card 25}."
fi

say "1 of 5: getting the programs (several GB the first time)"
podman pull -q "$image" >/dev/null
podman build -q -t "$search" "$here" >/dev/null
if [ ${#device[@]} -gt 0 ] && ! "${box[@]}" --network none "$image" python -c 'import torch, sys; sys.exit(not torch.cuda.is_available())'; then
	die "The container does not reach the graphics card. After an update of NVIDIA's driver, run this once, then try again:
sudo nvidia-ctk cdi generate --output=/etc/cdi/nvidia.yaml
To go on without the graphics card: CPU=1 ./run.sh …"
fi

say "2 of 5: getting the models (about 2 GB the first time)"
"${reader[@]}" "$image" python /pilot/read.py --ocr "$ocr" --prepare
"${finder[@]}" "$search" qmd pull

say "3 of 5: reading $files files from $docs"
"${reader[@]}" --network none -e HF_HUB_OFFLINE=1 --mount "type=bind,src=$docs,dst=/docs,ro=true" \
	"$image" python /pilot/read.py --ocr "$ocr"

say "4 of 5: making the index"
"${finder[@]}" --network none "$search" node /pilot/index.mjs

say "5 of 5: asking the questions"
"${finder[@]}" --network none --mount "type=bind,src=$questions,dst=/questions.txt,ro=true" "$search" node /pilot/ask.mjs

say "The report, with passages from your documents: $work/report.html"
echo "The numbers alone, without names or text of your documents: $work/summary.txt"
echo
cat "$work/summary.txt"
