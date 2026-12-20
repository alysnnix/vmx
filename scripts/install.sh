#!/usr/bin/env bash
set -euo pipefail

# Universal Linux x86_64 installer for vmx (Ubuntu, Debian, Fedora, Arch, openSUSE, Alpine)
# Usage:
#   curl -fsSL https://vmx.aly.run/install.sh | bash
#   curl -fsSL https://vmx.aly.run/install.sh | bash -s -- --install-deps

REPO="alysnnix/vmx"
INSTALL_DIR="${VMX_INSTALL_DIR:-$HOME/.local/bin}"
CH_VERSION="${VMX_CH_VERSION:-v55.0}"
AUTO_DEPS=false

for arg in "$@"; do
  case "$arg" in
    --install-deps) AUTO_DEPS=true ;;
  esac
done

if [[ "$(uname -s)" != "Linux" ]] || [[ "$(uname -m)" != "x86_64" ]]; then
  echo "[vmx] error: this installer targets Linux x86_64. For macOS/Windows see https://vmx.aly.run/docs/" >&2
  exit 1
fi

mkdir -p "${INSTALL_DIR}"

echo "[vmx] fetching latest release from github.com/${REPO}..."
TAG="${VMX_VERSION:-$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p' | head -n 1)}"
if [[ -z "${TAG}" ]]; then
  echo "[vmx] error: could not determine latest release tag." >&2
  exit 1
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
echo "[vmx] downloading vmx ${TAG}..."
curl -fsSL -o "${TMP}/vmx-linux-amd64" "${BASE_URL}/vmx-linux-amd64"
curl -fsSL -o "${TMP}/vmx-server-linux-amd64" "${BASE_URL}/vmx-server-linux-amd64"
echo "[vmx] verifying SHA-256 checksums..."
command -v sha256sum >/dev/null 2>&1 || { echo "sha256sum is required to verify binaries" >&2; exit 1; }
curl -fsSL -o "${TMP}/checksums.txt" "${BASE_URL}/checksums.txt"
(cd "${TMP}" && grep -E 'vmx(-server)?-linux-amd64$' checksums.txt | sha256sum -c -)

install -m 0755 "${TMP}/vmx-linux-amd64" "${INSTALL_DIR}/vmx"
install -m 0755 "${TMP}/vmx-server-linux-amd64" "${INSTALL_DIR}/vmx-server"

if ! command -v cloud-hypervisor >/dev/null 2>&1 && [[ ! -x "${INSTALL_DIR}/cloud-hypervisor" ]]; then
  echo "[vmx] installing cloud-hypervisor ${CH_VERSION} static binary..."
  curl -fsSL -o "${TMP}/cloud-hypervisor" \
    "https://github.com/cloud-hypervisor/cloud-hypervisor/releases/download/${CH_VERSION}/cloud-hypervisor-static"
  install -m 0755 "${TMP}/cloud-hypervisor" "${INSTALL_DIR}/cloud-hypervisor"
fi

MISSING=()
for bin in pasta nft xorriso qemu-img; do
  command -v "${bin}" >/dev/null 2>&1 || MISSING+=("${bin}")
done

if [[ ${#MISSING[@]} -gt 0 ]]; then
  echo "[vmx] missing host tools: ${MISSING[*]}"
  if command -v apt-get >/dev/null 2>&1; then
    CMD="sudo apt-get update && sudo apt-get install -y passt nftables xorriso qemu-utils"
  elif command -v dnf >/dev/null 2>&1; then
    CMD="sudo dnf install -y passt nftables xorriso qemu-img"
  elif command -v pacman >/dev/null 2>&1; then
    CMD="sudo pacman -S --needed --noconfirm passt nftables libisoburn qemu-img"
  elif command -v zypper >/dev/null 2>&1; then
    CMD="sudo zypper install -y passt nftables xorriso qemu-tools"
  elif command -v apk >/dev/null 2>&1; then
    CMD="sudo apk add passt nftables xorriso qemu-img"
  else
    CMD=""
  fi
  if [[ -n "${CMD}" ]]; then
    if [[ "${AUTO_DEPS}" == "true" ]]; then
      echo "[vmx] installing host dependencies: ${CMD}"
      bash -c "${CMD}"
    else
      echo "[vmx] run to install missing host dependencies (or re-run with --install-deps):"
      echo "  ${CMD}"
    fi
  fi
fi

if [[ ":${PATH}:" != *":${INSTALL_DIR}:"* ]]; then
  echo "[vmx] add ${INSTALL_DIR} to your PATH:"
  echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
fi

echo "[vmx] running vmx doctor..."
PATH="${INSTALL_DIR}:${PATH}" "${INSTALL_DIR}/vmx" doctor || true
