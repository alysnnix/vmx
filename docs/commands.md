# CLI Command Reference

## Where files go

- `VMX_STATE_DIR`: one folder for everything `vmx` writes (`images/`, `logs/`, and `runs/`, the disks of running jobs). It must be an absolute path to a folder that already exists. `vmx` never creates it and never falls back to another place, so when its disk is not mounted every command fails instead of filling the disk underneath.
- Without it, images and logs go to `$XDG_DATA_HOME/vmx` (`~/.local/share/vmx`) and running jobs go to `$TMPDIR` (`/tmp`). If that folder is kept in RAM (tmpfs), each job's disk uses memory, and `vmx` prints a warning.

To move an existing setup, stop `vmx`, create the folder, and copy the contents of `~/.local/share/vmx` into it with `cp -a --sparse=always`.

## Priority

- `VMX_NICE`: CPU niceness of every microVM, from `0` (same as other programs) to `19` (lowest). The default is `10`, so a job yields to what you are doing. On disk schedulers with priorities (BFQ), Linux derives the disk priority from it too, unless the program that started vmx already set one.

`vmx service install` copies both variables into the unit. With the Home Manager module, use `programs.vmx.stateDir` and `programs.vmx.nice`.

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

Provisions `~/.local/share/vmx/images/vmx-runner-ubuntu-24.04.raw` inside a rootless Cloud Hypervisor microVM with Docker Engine, `docker-buildx`, GitHub Actions Runner, the GitHub CLI (`gh`), common build tools, and `/opt/vmx/job-started.sh`.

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
- `--cache-job <name>`: keep a dependency cache for this repository, filled by the job with this name (off by default)
- `--cache-size <GiB>`: maximum size of that cache (default `20`)

### Dependency cache

Every job starts from the same image, so it downloads and builds its dependencies again. With `--cache-job`, `vmx` keeps one cache disk per repository at `cache/<owner>@<repo>.raw`, next to `images/`, and mounts it in each job at `/opt/vmx/cache`:

| Job | `VMX_CACHE_MODE` | Access |
| --- | --- | --- |
| The `--cache-job` of a push to the default branch | `rw` | A private copy. It replaces the cache only if the job succeeds |
| Every other job, pull requests included | `ro` | Read-only, enforced by the hypervisor |
| Any job before the first successful fill | unset | No cache |

`vmx` does not decide what goes in the cache: point your tools at `$VMX_CACHE_DIR` when it is set. For example, with Nix:

```sh
nix build --extra-substituters "file://$VMX_CACHE_DIR/nix?trusted=1" .#app
if [ "$VMX_CACHE_MODE" = rw ]; then
  nix copy --to "file://$VMX_CACHE_DIR/nix?compression=zstd" .#app
fi
```

The job that fills the cache first copies it, so pick one job and expect that copy in its start time. A cache more than 85% full starts over on the next fill. When the disk has less free space than `--cache-size`, the cache is not updated. `vmx gc --all` deletes it.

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
