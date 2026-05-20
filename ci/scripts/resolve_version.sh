#!/usr/bin/env sh
set -eu

if [ -n "${CI_COMMIT_TAG:-}" ]; then
  VERSION="$CI_COMMIT_TAG"
elif [ -f VERSION ]; then
  RAW_VERSION="$(tr -d '[:space:]' < VERSION)"
  if [ -z "$RAW_VERSION" ]; then
    echo "VERSION file is empty" >&2
    exit 1
  fi
  VERSION="${RAW_VERSION}-dev.${CI_COMMIT_SHORT_SHA:-local}"
else
  VERSION="0.0.0-dev.${CI_COMMIT_SHORT_SHA:-local}"
fi

printf '%s\n' "$VERSION"
