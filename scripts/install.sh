#!/usr/bin/env bash
set -euo pipefail

REPO="VincentZyu233/go-http-file-server"
TAG="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | grep -oE '"tag_name":\s*"[^"]+"' | head -n1 | cut -d'"' -f4)"

if [ -z "$TAG" ]; then
  echo "Failed to fetch latest release tag" >&2
  exit 1
fi

ASSET="go-http-file-server-${TAG}-linux-amd64"
URL="https://github.com/${REPO}/releases/download/${TAG}/${ASSET}"

if [ "$(id -u)" -eq 0 ]; then
  BIN_DIR="/usr/local/bin"
else
  BIN_DIR="${HOME}/.local/bin"
  mkdir -p "$BIN_DIR"
fi

TMP_FILE="$(mktemp)"
echo "Downloading ${URL} ..."
curl -fL "$URL" -o "$TMP_FILE"
chmod +x "$TMP_FILE"

mv -f "$TMP_FILE" "${BIN_DIR}/go-http-file-server"
ln -sf "${BIN_DIR}/go-http-file-server" "${BIN_DIR}/ghfs"

echo "Installed ${TAG} to ${BIN_DIR}/go-http-file-server (alias: ghfs)"
echo "Usage: ghfs [path]  (default: current directory)"
