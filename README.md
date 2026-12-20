<div align="center">

<a href="https://vmx.aly.run">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="site/assets/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="site/assets/logo-light.svg" />
    <img src="site/assets/logo-dark.svg" alt="vmx - Ephemeral local CI microVMs" width="420" />
  </picture>
</a>

### Ephemeral local CI runners inside isolated Linux microVMs

[![Release](https://img.shields.io/github/v/release/alysnnix/vmx?style=flat-square&color=38BDF8)](https://github.com/alysnnix/vmx/releases/latest)
[![Platform](https://img.shields.io/badge/platform-linux%20%7C%20macos%20%7C%20windows-181818?style=flat-square)](docs/getting-started.md)
[![License](https://img.shields.io/github/license/alysnnix/vmx?style=flat-square&color=4ADE80)](LICENSE)
[![Docs](https://img.shields.io/badge/docs-vmx.aly.run-000000?style=flat-square)](https://vmx.aly.run)

[Website](https://vmx.aly.run) · [Getting Started](docs/getting-started.md) · [CLI Reference](docs/commands.md) · [Security](docs/security.md) · [Control Plane](docs/control-plane.md)

</div>

---

Run your GitHub Actions workflows on your own Linux machine inside disposable [Cloud Hypervisor](https://www.cloudhypervisor.org/) microVMs, 100% rootless (zero `sudo`), with Docker Engine pre-installed and strict per-developer actor enforcement.

- **~2s cold boot** with pre-baked Ubuntu 24.04 runner images
- **100% rootless isolation**: `pasta` + `nftables` inside an unprivileged user/network namespace blocks your host, LAN, and Tailscale
- **Docker inside jobs**: supports `docker build`, `services:`, and container actions out of the box
- **Per-developer security**: commits only run on the machine of the person who triggered them (`github.actor`), enforced in 3 independent layers
- **Zero-server or Control Plane**: start immediately with `vmx watch owner/repo`, or scale to a team with `vmx-server` + `vmx up`

---

## Install

### Ubuntu / Debian / Arch / Fedora (any Linux x86_64)

```bash
curl -fsSL https://raw.githubusercontent.com/alysnnix/vmx/main/scripts/install.sh | bash
```

Installs prebuilt `vmx`, `vmx-server`, and `cloud-hypervisor` into `~/.local/bin` and checks host dependencies (`passt`, `nftables`, `xorriso`, `qemu-utils`).

### Nix / NixOS (all runtime deps bundled)

```bash
curl -fsSL https://raw.githubusercontent.com/alysnnix/vmx/main/scripts/install-nix.sh | bash
```

Or directly with `nix`:

```bash
# Install into your profile
nix profile install github:alysnnix/vmx

# Or run without installing
nix run github:alysnnix/vmx -- doctor
```

#### Home Manager

Add `vmx` to your flake inputs and import `homeManagerModules.default`:

```nix
# flake.nix
{
  inputs.vmx.url = "github:alysnnix/vmx";
}

# home.nix
{ inputs, ... }:
{
  imports = [ inputs.vmx.homeManagerModules.default ];

  programs.vmx = {
    enable = true;

    # Optional: auto-run `vmx watch` as a systemd user service
    # watch = {
    #   enable = true;
    #   repo = "alysnnix/vmx";
    # };
  };
}
```

Verify your host supports KVM and all prerequisites:

```bash
vmx doctor
```

---

## Quickstart (3 steps, no server needed)

### 1. Bake a dedicated image for your repository

```bash
vmx setup https://github.com/owner/repo
```

`vmx setup` inspects the repository root and `.github/workflows/*.yml`, detects toolchains (Go, Node, pnpm, Bun, Yarn, Rust, Python, Docker), and bakes a ready-to-run microVM image locally.

### 2. Update `runs-on` in your workflow (1 command or 1 line)

Run `vmx init` in your repository (or `vmx init --solo` for a single-developer repo) to rewrite `.github/workflows/*.yml` automatically:

```bash
vmx init
```

Or add the short `runs-on` expression manually:

```yaml
jobs:
  ci:
    # Multi-developer safe (each developer runs only their own jobs):
    runs-on: ${{ vars[format('VMX_{0}', github.actor)] || 'ubuntu-latest' }}
    # Or for solo repos (50 chars):
    # runs-on: ${{ vars.VMX_RUNNER || 'ubuntu-latest' }}
```

When your machine is online, jobs route to `vmx-<your-login>`. When you stop `vmx`, jobs automatically fall back to `ubuntu-latest`.

### 3. Watch your repository

```bash
vmx watch owner/repo
```

`vmx watch` adds your GitHub login to `vars.VMX_ONLINE`, polls for your queued jobs, generates ephemeral JIT runner tokens, executes each job in a fresh microVM, and removes your login from `vars.VMX_ONLINE` cleanly on `Ctrl+C`.

---

## CLI Reference

| Command | Description |
| --- | --- |
| `vmx doctor` | Verify `/dev/kvm` access and runtime binaries |
| `vmx image pull` | Download Cloud Hypervisor firmware and Ubuntu 24.04 base image |
| `vmx image build` | Provision the base runner image (Docker + GitHub Actions Runner + actor hook) |
| `vmx setup <repo-url>` | Auto-detect repo stack and bake a dedicated CI microVM image |
| `vmx watch <repo>` | Serverless mode: watch a repo and run your queued jobs locally |
| `vmx list` | List all local VM images with actual on-disk sparse usage |
| `vmx rm <name \| owner/repo \| --all>` | Delete local VM images |
| `vmx run [flags]` | Boot a single disposable microVM for a shell command or JIT job |
| `vmx up [flags]` | Persistent daemon mode connected to a `vmx-server` control plane |
| `vmx version` | Print CLI version |

---

## vmx vs nektos/act

`nektos/act` and `vmx` solve different problems and complement each other: **`act`** is a local Docker emulator for testing workflow YAML offline before pushing, while **`vmx`** is a real, ephemeral CI runner inside a KVM microVM that connects to your Git provider, produces real PR status checks, and replaces `ubuntu-latest` minutes.

| Aspect | nektos/act | vmx |
| --- | --- | --- |
| Role | Local offline YAML emulator | Real CI runner connected to GitHub / GitLab / Gitea / Bitbucket |
| Official PR status checks & rulesets | No (terminal output only) | Yes (real checks that unblock branch protection) |
| CI minutes / billing cost | Does not reduce (PRs still run in the cloud) | Eliminates cloud runner minutes when your machine is online |
| Runner runtime | Partial reimplementation of Actions | Official `actions/runner` binary on Ubuntu 24.04 |
| Isolation boundary | Docker container (shared host kernel) | Cloud Hypervisor KVM microVM (dedicated kernel + disposable disk) |
| Network isolation (host / LAN / Tailscale) | Standard Docker networking | Rootless `pasta` + `nftables` blocking host, RFC1918, Tailscale, IPv6 |
| Docker in jobs (`docker build`, `services:`) | Requires mounting host `docker.sock` | Native Docker Engine inside the isolated microVM |
| Repository secrets | Must be duplicated into local `.secrets` files | Delivered directly from the Git provider per job |
| Automatic cloud fallback | N/A | Falls back to `ubuntu-latest` automatically when offline |

---

## Documentation

- Live site: [vmx.aly.run](https://vmx.aly.run)
- [Getting Started](docs/getting-started.md)
- [Command Reference](docs/commands.md)
- [Security & Network Isolation](docs/security.md)
- [Control Plane & Team Mode (`vmx-server` + `vmx up`)](docs/control-plane.md)

---

## Contributing

Contributions are welcome! To collaborate on `vmx`:

1. **Open an issue first** to describe the bug, feature, or improvement you want to work on.
2. **Anyone can open a pull request** for now.
3. **Review cadence:** PRs are reviewed on a best-effort basis as time permits.
4. **Requirements:** Commits must be cryptographically signed (verified GitHub key) and pass all CI quality gates (`<= 120` lines per Go file, `<= 60` lines per function, `gofmt`, `go vet`, and `go test -race`).

See [CONTRIBUTING.md](CONTRIBUTING.md) for details.

---

## License

`vmx` is open-source software licensed under the [MIT License](LICENSE).
