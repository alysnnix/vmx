#!/usr/bin/env bash
set -euo pipefail

# Universal Linux x86_64 installer for vmx (Ubuntu, Debian, Fedora, Arch, etc.)
# Usage: curl -fsSL https://vmx.aly.run/install.sh | bash

REPO="alysnnix/vmx"
INSTALL_DIR="${VMX_INSTALL_DIR:-$HOME/.local/bin}"
CH_VERSION="${VMX_CH_VERSION:-v55.0}"

if [[ "$(uname -s)" != "Linux" ]] || [[ "$(uname -m)" != "x86_64" ]]; then
  echo "[vmx] error: vmx v0.3 currently supports Linux x86_64 only." >&2
  exit 1
fi

mkdir -p "${INSTALL_DIR}"

echo "[vmx] fetching latest release metadata from github.com/${REPO}..."
TAG="${VMX_VERSION:-$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name": "\([^"]*\)".*/\1/p' | head -n 1)}"
if [[ -z "${TAG}" ]]; then
  echo "[vmx] error: could not determine latest release tag." >&2
  exit 1
fi

BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
echo "[vmx] installing vmx ${TAG} into ${INSTALL_DIR}..."
curl -fsSL -o "${INSTALL_DIR}/vmx" "${BASE_URL}/vmx-linux-amd64"
curl -fsSL -o "${INSTALL_DIR}/vmx-server" "${BASE_URL}/vmx-server-linux-amd64"
chmod +x "${INSTALL_DIR}/vmx" "${INSTALL_DIR}/vmx-server"

# Install static cloud-hypervisor binary if missing (not packaged in Ubuntu apt)
if ! command -v cloud-hypervisor >/dev/null 2>&1 && [[ ! -x "${INSTALL_DIR}/cloud-hypervisor" ]]; then
  echo "[vmx] installing cloud-hypervisor ${CH_VERSION} static binary..."
  curl -fsSL -o "${INSTALL_DIR}/cloud-hypervisor" \
    "https://github.com/cloud-hypervisor/cloud-hypervisor/releases/download/${CH_VERSION}/cloud-hypervisor-static"
  chmod +x "${INSTALL_DIR}/cloud-hypervisor"
fi

# Check system packages (pasta, nft, xorriso, qemu-img)
MISSING=()
for bin in pasta nft xorriso qemu-img; do
  command -v "${bin}" >/dev/null 2>&1 || MISSING+=("${bin}")
done

if [[ ${#MISSING[@]} -gt 0 ]]; then
  echo "[vmx] missing host tools: ${MISSING[*]}"
  if command -v apt-get >/dev/null 2>&1; then
    echo "[vmx] Ubuntu/Debian install command:"
    echo "  sudo apt-get update && sudo apt-get install -y passt nftables xorriso qemu-utils"
  elif command -v dnf >/dev/null 2>&1; then
    echo "[vmx] Fedora install command:"
    echo "  sudo dnf install -y passt nftables xorriso qemu-img"
  elif command -v pacman >/dev/null 2>&1; then
    echo "[vmx] Arch Linux install command:"
    echo "  sudo pacman -S --needed passt nftables libisoburn qemu-img"
  fi
fi

if [[ ":${PATH}:" != *":${INSTALL_DIR}:"* ]]; then
  echo "[vmx] add ${INSTALL_DIR} to your PATH:"
  echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
fi

echo "[vmx] running vmx doctor..."
PATH="${INSTALL_DIR}:${PATH}" "${INSTALL_DIR}/vmx" doctor || true
