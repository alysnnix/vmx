# Security & Network Isolation

`vmx` is designed so untrusted or team code can never touch your host filesystem, your local network, or your Tailscale tailnet, and another developer's commits never execute on your machine.

## Why strangers cannot run CI on your PC

GitHub self-hosted runner labels (such as `vmx-alysnnix`) are **not global**. Every ephemeral JIT runner token is scoped to a single `owner/repo` that **you** explicitly configured via `vmx watch owner/repo` or by installing your GitHub App on that repository.

If someone puts `runs-on: vmx-alysnnix` in another repository, your machine never hears about it and never issues a runner for it.

## 3-Layer Actor Enforcement

Even inside a shared private repository with teammates, `vmx` enforces that only jobs triggered by your own GitHub login execute on your machine:

1. **Control Plane / Watcher check:** `vmx-server` and `vmx watch` verify that the webhook `sender` or workflow `actor` / `triggering_actor` matches the `vmx-<actor>` label before ever generating a JIT runner token.
2. **Local Daemon check:** `vmx up` rejects any dispatched `run_job` whose `expected_actor` does not match the local user's configured GitHub login.
3. **In-VM Hook (`ACTIONS_RUNNER_HOOK_JOB_STARTED`):** `/opt/vmx/job-started.sh` runs inside the microVM before `git checkout` or any workflow step. If `GITHUB_ACTOR` or `GITHUB_TRIGGERING_ACTOR` does not match `VMX_EXPECTED_ACTOR`, the runner aborts immediately with exit code `1`.

`pull_request_target` jobs can read repository secrets, so the watcher and the hook refuse them. Start `vmx watch` with `--allow-pr-target` to accept them, only for workflows that never run code from the pull request. The actor and fork rules still apply.

## MicroVM & Rootless Network Isolation

Each job runs inside a fresh [Cloud Hypervisor](https://www.cloudhypervisor.org/) microVM over KVM:

- **Dedicated Linux kernel per job:** hardware virtualization isolation (same security boundary used by AWS Lambda/Firecracker).
- **Disposable disk:** each job gets an empty qcow2 overlay in a temporary directory (inside `VMX_STATE_DIR` when set), deleted immediately on exit. It holds everything the job writes; the image below it is only read, so no job can change it. Zero host folders (`virtiofs`) or Docker sockets are shared.
- **Optional dependency cache (`vmx watch --cache-job`):** the only state that outlives a job. The hypervisor attaches it read-only, so root in the guest cannot change it. Only a push to the default branch gets a writable copy, and that copy replaces the cache only after GitHub confirms that this exact job succeeded on this exact runner and that its commit is on the default branch (a tag named like the branch does not count). A pull request that lands on that runner cannot publish what it wrote.
- **100% rootless `pasta` + `nftables` namespace:** `vmx` launches an unprivileged user/network namespace via `pasta --config-net --no-map-gw`, creates an isolated `vm0` TAP (`10.200.0.0/30`), and loads an `nftables` policy inside the namespace without touching host interfaces or requiring `sudo`:
  - `input` chain drops all packets arriving from `vm0` (blocks host/namespace ports).
  - `forward` chain drops RFC1918 (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`), link-local (`169.254.0.0/16`), CGNAT/Tailscale (`100.64.0.0/10`), loopback (`127.0.0.0/8`), and IPv6 ULA/link-local/Tailscale (`fc00::/7`, `fe80::/10`, `fd7a:115c:a1e0::/48`, `::1/128`).
  - Only public internet egress (NAT) is permitted so the runner can reach GitHub and package registries.
- **Resource caps:** vCPU, RAM, disk size, and hard execution timeouts are enforced per job.

## Honest Scope & Residual Risks

- **Public repositories with fork PRs:** do not run `vmx` on public repos where external contributors can trigger workflows unless you understand the risks; actor checks still block non-owner triggers.
- **Merged PRs:** once you merge a teammate's PR into `main`, the resulting push is authored by you (`github.actor`), so the code runs inside your isolated microVM with access to repo secrets (identical to GitHub-hosted runners).
- **Hypervisor escape:** the remaining boundary is KVM + Cloud Hypervisor.
