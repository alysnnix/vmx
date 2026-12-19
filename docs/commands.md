# CLI Command Reference

## `vmx doctor`

Checks `/dev/kvm` read/write access and verifies that `cloud-hypervisor`, `pasta`, `nft`, `xorriso`, and `qemu-img` are available. Override any binary path via environment variables:

- `VMX_CH_BIN`
- `VMX_PASTA_BIN`
- `VMX_NFT_BIN`
- `VMX_XORRISO_BIN`
- `VMX_QEMU_IMG_BIN`

## `vmx image pull [--force]`

Downloads `hypervisor-fw` and the stock Ubuntu 24.04 minimal cloud image into `~/.local/share/vmx/images/`.

## `vmx image build [flags]`

Provisions `~/.local/share/vmx/images/vmx-runner-ubuntu-24.04.raw` inside a rootless Cloud Hypervisor microVM with Docker Engine, `docker-buildx`, GitHub Actions Runner, common build tools, and `/opt/vmx/job-started.sh`.

- `--runner-version <ver>`: GitHub Actions Runner version (default `2.339.1`)
- `--disk <GiB>`: disk size in GiB (default `10`)
- `--force`: rebuild even if the runner image already exists

## `vmx setup [flags] <repo-url | owner/repo>`

Inspects a GitHub repository, detects its build/test stack, and bakes a dedicated image at `~/.local/share/vmx/images/repo-<owner>-<repo>.raw`.

- `--force`: rebuild even if the repo image already exists
- `--disk <GiB>`: disk size in GiB (default `10`)
- `--token <tok>`: GitHub token (defaults to `GITHUB_TOKEN`, `GH_TOKEN`, or `gh auth token`)

## `vmx watch [flags] <repo-url | owner/repo>`

Serverless local mode. Adds your GitHub login to `vars.VMX_ONLINE`, polls queued jobs labeled `vmx-<login>` triggered by your account, generates ephemeral JIT runner configs, and runs each job inside a fresh microVM. Removes your login from `vars.VMX_ONLINE` on `SIGINT`/`SIGTERM`.

- `--interval <duration>`: poll interval (default `5s`)
- `--max-jobs <n>`: maximum concurrent microVMs (default `1`)
- `--login <user>`: GitHub login (auto-detected if omitted)
- `--cpus <n>`, `--mem <MiB>`, `--disk <GiB>`: per-VM resource limits

## `vmx list` (alias: `vmx ls`)

Lists all local VM images (`repo`, `runner`, `base`) with their associated repository, detected stacks, actual on-disk sparse usage, and modification time.

## `vmx rm <name | owner/repo | --all>` (alias: `vmx delete`)

Deletes one or more local VM images by image name, `owner/repo`, or `--all`.

## `vmx run [flags]`

Boots a single disposable microVM for either an ad-hoc shell command or a GitHub Actions JIT runner job.

- `--cmd <shell>`: run a shell command inside an isolated microVM
- `--jit-config <base64>`: run a GitHub Actions JIT runner job
- `--expected-actor <login>`: required when `--jit-config` is set
- `--repo <owner/repo>`: prefer the repo-specific image if built via `vmx setup`
- `--cpus <n>`, `--mem <MiB>`, `--disk <GiB>`, `--timeout <duration>`
- `--verbose`: print full serial console output

## `vmx up [flags]`

Starts the persistent local daemon connected to a `vmx-server` control plane over WebSocket (`ws://` or `wss://`).

- `--server <url>`: control plane base URL (or `VMX_SERVER_URL`)
- `--token <tok>`: bearer auth token (or `VMX_AUTH_TOKEN`)
- `--login <user>`: your GitHub login (auto-detected via `gh` if omitted)
- `--max-jobs <n>`: concurrent microVM slots (default `1`)
