# vX.Y.Z

> One-line summary of what this release ships.

## Highlights
- Key user-facing improvement or capability

## Security
- Security fix or hardening item (reference issue/PR)

## Features
- New command, provider, or platform capability

## Bug Fixes
- Fix description (reference issue/PR)

## Install / Upgrade

**Universal Linux (no Nix required):**
```bash
curl -fsSL https://raw.githubusercontent.com/alysnnix/vmx/main/scripts/install.sh | sh
```

**Nix / Home Manager:**
```bash
nix profile upgrade vmx
# or update your flake input: nix flake update vmx
```

## Verification
All release binaries are verified via `checksums.txt`:
```bash
sha256sum -c checksums.txt
```

**Full Changelog:** https://github.com/alysnnix/vmx/compare/vPREV...vX.Y.Z
