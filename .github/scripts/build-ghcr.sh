#!/usr/bin/env bash
set -euo pipefail

version=${1:?version required}
image="local/new-api:$GITHUB_SHA"
platforms=(linux/amd64 linux/arm64)
log=$(mktemp)
trap 'rm -f -- "$log"' EXIT
printf '%s\n' "$version" > VERSION

gha-egress
docker system df
start=$SECONDS
docker buildx build --progress plain --platform "$(IFS=,; echo "${platforms[*]}")" \
  --build-arg HTTPS_PROXY --build-arg https_proxy \
  --build-arg "GOPROXY=$GOPROXY" --build-arg "BUN_CONFIG_REGISTRY=$BUN_CONFIG_REGISTRY" \
  --build-arg DEBIAN_MIRROR=mirrors.ustc.edu.cn \
  --provenance=false --sbom=false --load --tag "$image" . 2>&1 | tee "$log"
elapsed=$((SECONDS - start))
for platform in "${platforms[@]}"; do
  arch=$(docker image inspect --platform "$platform" "$image" --format '{{.Os}}/{{.Architecture}}')
  [[ $arch == "$platform" ]]
  actual=$(docker run --pull never --rm --platform "$platform" --network none "$image" --version)
  [[ $actual == "$version" ]]
  echo "Verified $platform $actual"
done
hits=$(grep -cE '^#[0-9]+ CACHED' "$log" || true)
{
  echo "### $version (${platforms[*]})"
  echo "Build time $elapsed s, $hits cached steps"
  echo 'Verified the image platform and embedded application version.'
} | tee -a "$GITHUB_STEP_SUMMARY"
docker system df
