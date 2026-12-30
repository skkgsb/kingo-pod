#!/bin/bash
# For the CI: images/<folder> as kingo2-images.yml builds it, with that
# workflow's BuildKit, and then in this user's Podman as localhost/<folder>:ci.
set -euo pipefail
buildkit=$(sed -n 's/^ *BUILDKIT: *\([^ ]*\).*/\1/p' .github/workflows/kingo2-images.yml)
[ -n "$buildkit" ] || { echo "no BUILDKIT in kingo2-images.yml" >&2; exit 1; }
docker buildx create --use --name kingo --driver-opt "image=$buildkit"
docker buildx build "images/$1" --build-context shared=images/shared --provenance=false --output type=oci,dest=/tmp/image.tar
docker buildx rm kingo
podman tag "$(podman load -q -i /tmp/image.tar | tail -1 | sed 's/.*: //')" "localhost/$1:ci"
rm /tmp/image.tar
podman image ls
df -h / | tail -1
