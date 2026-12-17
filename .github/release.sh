#!/usr/bin/env bash
set -euo pipefail

# After a merge, GitHub records the resulting commit for merge, squash and rebase.
pr=$(gh api "repos/$GITHUB_REPOSITORY/commits/$GITHUB_SHA/pulls" |
  jq -r '.[] | select(.merged_at and .base.ref == env.GITHUB_REF_NAME and .merge_commit_sha == env.GITHUB_SHA) | .number')
if [[ -z "$pr" ]]; then
  echo "No merged PR for $GITHUB_SHA, skipping release."
  exit 0
fi

latest_version() {
  git tag --sort=-version:refname "$@" | awk '/^v[0-9]+\.[0-9]+\.[0-9]+$/ { print; exit }'
}

if [[ -n "$(latest_version --points-at "$GITHUB_SHA")" ]]; then
  echo "Already tagged $GITHUB_SHA, skipping release."
  exit 0
fi
latest=$(latest_version)
version=v1.0.0
if [[ -n "$latest" ]]; then
  version="${latest%.*}.$((${latest##*.} + 1))"
fi

mkdir dist
for target in linux/amd64 darwin/arm64 darwin/amd64 windows/amd64; do
  name="fillcheck-$version-${target/\//-}"
  binary=fillcheck
  if [[ "$target" == windows/* ]]; then binary=fillcheck.exe; fi
  GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0 \
    go build -trimpath -ldflags "-X main.version=$version" -o "$binary" ./cmd/fillcheck
  if [[ "$target" == windows/* ]]; then
    zip -q "dist/$name.zip" fillcheck.exe Fillcheck-Web.cmd README.md tools/fetch-aapl.ps1
  else
    tar -czf "dist/$name.tar.gz" fillcheck README.md tools/fetch-aapl.ps1
  fi
done

gh release create "$version" dist/* Fillcheck.html --target "$GITHUB_SHA" \
  --title "Fillcheck $version" --generate-notes
