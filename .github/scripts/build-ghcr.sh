#!/usr/bin/env bash
set -euo pipefail

version=${1:?version required}
image="local/new-api:$GITHUB_SHA"
log=$(mktemp)
trap 'rm -f -- "$log"' EXIT
printf '%s\n' "$version" > VERSION

gha-egress
docker system df
start=$SECONDS
docker buildx build --progress plain --platform linux/amd64 \
  --build-arg HTTPS_PROXY --build-arg https_proxy \
  --build-arg "GOPROXY=$GOPROXY" --build-arg "BUN_CONFIG_REGISTRY=$BUN_CONFIG_REGISTRY" \
  --build-arg DEBIAN_MIRROR=mirrors.aliyun.com \
  --provenance=false --sbom=false --load --tag "$image" . 2>&1 | tee "$log"
elapsed=$((SECONDS - start))
platform=$(docker image inspect "$image" --format '{{.Os}}/{{.Architecture}}')
[[ $platform == linux/amd64 ]]
actual=$(docker run --rm --network none "$image" --version)
[[ $actual == "$version" ]]
hits=$(grep -cE '^#[0-9]+ CACHED' "$log" || true)
{
  echo "### $version ($platform)"
  echo "Build time $elapsed s, $hits cached steps"
  echo 'Verified the image platform and embedded application version.'
} | tee -a "$GITHUB_STEP_SUMMARY"
docker system df
