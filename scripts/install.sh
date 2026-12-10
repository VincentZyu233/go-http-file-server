#!/usr/bin/env bash
set -euo pipefail

CYAN='\033[0;36m'
BLUE='\033[0;34m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
RED='\033[0;31m'
NC='\033[0m'

REPO="VincentZyuApps/go-http-file-server"
echo -e "${CYAN}🔍 Checking latest release for ${REPO}...${NC}"
LATEST_URL="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest")"
TAG="${LATEST_URL##*/}"

if [ -z "$TAG" ] || [ "$TAG" = "latest" ]; then
  echo -e "${RED}❌ Failed to fetch latest release tag${NC}" >&2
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
echo -e "${BLUE}⬇️ Downloading ${URL} ...${NC}"
curl -fL "$URL" -o "$TMP_FILE"
chmod +x "$TMP_FILE"

mv -f "$TMP_FILE" "${BIN_DIR}/go-http-file-server"
ln -sf "${BIN_DIR}/go-http-file-server" "${BIN_DIR}/ghfs"

echo -e "${GREEN}✅ Installed ${TAG} to ${BIN_DIR}/go-http-file-server (alias: ghfs)${NC}"
echo -e "${YELLOW}💡 Usage: ghfs [--dir <path>] [--port 5246]  (default: current directory)${NC}"
