# Getting Started with vmx

This guide walks through installing `vmx` on Linux (`x86_64`), building your first repository microVM image, and running a live GitHub Actions workflow locally.

## Prerequisites

- **OS:** Linux `x86_64` with KVM enabled (`/dev/kvm` readable and writable by your user)
- **GitHub CLI (`gh`):** authenticated with `gh auth login` (scopes: `repo`, `workflow`)
- **Nix (recommended):** installs `vmx` with all runtime dependencies pre-wrapped

Check `/dev/kvm` access:

```bash
ls -la /dev/kvm
```

If your user does not have access, add yourself to the `kvm` group and start a new login session.

## 1. Install vmx

```bash
nix profile install github:alysnnix/vmx
vmx doctor
```

Expected output:

```text
[OK     ] /dev/kvm           accessible read-write
[OK     ] cloud-hypervisor   /nix/store/.../bin/cloud-hypervisor
[OK     ] pasta              /nix/store/.../bin/pasta
[OK     ] nft                /nix/store/.../bin/nft
[OK     ] xorriso            /nix/store/.../bin/xorriso
[OK     ] qemu-img           /nix/store/.../bin/qemu-img
```

## 2. Prepare a repository image

```bash
vmx setup https://github.com/owner/repo
```

What happens under the hood:

1. Downloads `hypervisor-fw` and Ubuntu 24.04 minimal cloud image (cached in `~/.local/share/vmx/images/`).
2. Builds the base runner image (`vmx-runner-ubuntu-24.04.raw`) containing Docker Engine, `docker-buildx`, GitHub Actions Runner, and the `job-started.sh` actor hook.
3. Inspects `owner/repo` on GitHub (root files + `.github/workflows/*.yml`), detects its toolchains (Go, Node, pnpm, Bun, Yarn, Rust, Python, Docker), and bakes `repo-owner-repo.raw`.

List your local images at any time:

```bash
vmx list
```

## 3. Update your workflow file

Replace `runs-on: ubuntu-latest` in `.github/workflows/*.yml`:

```yaml
jobs:
  check:
    runs-on: ${{ contains(fromJSON(vars.VMX_ONLINE || '[]'), github.actor) && format('vmx-{0}', github.actor) || 'ubuntu-latest' }}
```

## 4. Start watching your repository

```bash
vmx watch owner/repo
```

Push a commit or dispatch the workflow with `gh workflow run`. Your microVM boots in ~2 seconds, verifies your GitHub actor via `ACTIONS_RUNNER_HOOK_JOB_STARTED`, executes the job, and deletes its ephemeral disk on exit.

Press `Ctrl+C` to stop watching; `vmx` automatically removes your login from `vars.VMX_ONLINE` so future runs fall back to `ubuntu-latest`.

## Cleaning up disk space

Every repo image is self-contained. If you only need one repo image, you can delete the base and runner images to save ~2.3 GiB:

```bash
vmx rm ubuntu-24.04-base vmx-runner-ubuntu-24.04
```

To remove a specific repo image or all images:

```bash
vmx rm owner/repo
# or
vmx rm --all
```
