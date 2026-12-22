#!/usr/bin/env bash
set -euo pipefail

# Nix / NixOS installer for vmx
# Usage: curl -fsSL https://vmx.aly.run/install-nix.sh | bash

if ! command -v nix >/dev/null 2>&1; then
  echo "[vmx] error: nix is not installed. Use https://vmx.aly.run/install.sh for non-Nix Linux." >&2
  exit 1
fi

echo "[vmx] installing vmx into your Nix profile (includes all runtime dependencies)..."
nix profile remove vmx >/dev/null 2>&1 || true
nix profile add github:alysnnix/vmx

echo "[vmx] installed: $(vmx version)"
vmx doctor
