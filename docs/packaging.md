# Packaging and Supply Chain Verification

Every `vmx` release is built reproducibly from tagged commits via `.github/workflows/release.yml` for Linux KVM (`amd64` and `arm64`).

## Native Linux Packages

### Debian / Ubuntu (`.deb`)
```bash
curl -fsSLO https://github.com/alysnnix/vmx/releases/latest/download/vmx_1.0.0_linux_amd64.deb
sudo apt install ./vmx_1.0.0_linux_amd64.deb
```

### Fedora / RHEL / openSUSE (`.rpm`)
```bash
curl -fsSLO https://github.com/alysnnix/vmx/releases/latest/download/vmx_1.0.0_linux_amd64.rpm
sudo dnf install ./vmx_1.0.0_linux_amd64.rpm
```

### Arch Linux (AUR `PKGBUILD`)
See `packaging/PKGBUILD` for the `vmx-bin` template.

### Nix Flakes and Home Manager
```bash
nix profile install github:alysnnix/vmx
```

## Verifying Integrity and Provenance

### SHA-256 Checksums
```bash
curl -fsSLO https://github.com/alysnnix/vmx/releases/latest/download/checksums.txt
sha256sum -c --ignore-missing checksums.txt
```

### GitHub Build Provenance Attestation
```bash
gh attestation verify vmx-linux-amd64 --repo alysnnix/vmx
```
