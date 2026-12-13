#!/bin/bash
# For the CI job "ollama" (test/sandbox/ollama_test.go): Ollama as a
# student starts it on a laptop, from its release on GitHub in one fixed
# version, checked by its checksum (sha256sum.txt of the release). It
# holds the context kp asks for (OLLAMA_CONTEXT_LENGTH, as kp keys add
# says) and gets the small model the job names (KINGO_TEST_OLLAMA_MODEL).
# One request at a time (OLLAMA_NUM_PARALLEL): each more one takes the
# memory of a whole context, and a Mac runner has 7 GB.
set -eu
version=v0.40.22
case "$(uname -s)-$(uname -m)" in
Darwin-arm64) file=ollama-darwin.tgz sum=52d17a0e4611b998c30aab437361a93503e0a9d0c9dc89e8f7eec21794aaa042 ;;
Linux-x86_64) file=ollama-linux-amd64.tar.zst sum=6145ff43ff5238ad5ff4ddec271f45ab87e6f068dd6be8c288b95417e78c4bc2 ;;
*) echo "no Ollama for $(uname -s)-$(uname -m) here" >&2; exit 1 ;;
esac
dir="$RUNNER_TEMP/ollama"
mkdir -p "$dir"
curl -fsSL --retry 3 -o "$RUNNER_TEMP/$file" "https://github.com/ollama/ollama/releases/download/$version/$file"
echo "$sum  $RUNNER_TEMP/$file" | shasum -a 256 -c -
case $file in
*.tgz) tar -xzf "$RUNNER_TEMP/$file" -C "$dir" ;;
*) zstd -dc "$RUNNER_TEMP/$file" | tar -xf - -C "$dir" ;;
esac
rm "$RUNNER_TEMP/$file"
# the Mac's has it at the top, Linux's in bin/
bin="$dir/ollama"
[ -f "$bin" ] || bin="$dir/bin/ollama"
echo "OLLAMA_BIN=$bin" >>"$GITHUB_ENV"
export OLLAMA_HOST=127.0.0.1:11434
OLLAMA_CONTEXT_LENGTH=65536 OLLAMA_NUM_PARALLEL=1 OLLAMA_KEEP_ALIVE=-1 \
	nohup "$bin" serve >"$RUNNER_TEMP/ollama.log" 2>&1 &
for _ in $(seq 1 60); do curl -fsS "http://$OLLAMA_HOST/api/version" && break; sleep 1; done
curl -fsS "http://$OLLAMA_HOST/api/version" >/dev/null || { echo "Ollama did not start:" >&2; cat "$RUNNER_TEMP/ollama.log" >&2; exit 1; }
echo
"$bin" pull "$KINGO_TEST_OLLAMA_MODEL"
"$bin" list
