# Contributing to vmx

Thank you for your interest in contributing to `vmx`!

## How to Contribute

1. **Open an issue first:** Before writing code, please open an [Issue](https://github.com/alysnnix/vmx/issues/new/choose) to describe the bug, feature, or improvement you want to work on.
2. **Pull requests are open to everyone:** Anyone can open a pull request right now.
3. **Review cadence:** PRs are reviewed on a best-effort basis as the maintainer has time available. Thank you for your patience!

## Git-Flow (PR -> main)

`vmx` uses a strict, single-branch `PR -> main` workflow:

- **No direct commits to `main`:** Direct pushes are blocked for everyone (including maintainers). Every change must land via a Pull Request.
- **Branch naming:** Create a topic branch from `main` using a prefix: `feat/<name>`, `fix/<name>`, `refactor/<name>`, `docs/<name>`, `ci/<name>`, or `chore/<name>`.
- **Squash merge only:** PRs are squashed into `main` to keep a clean, linear history, and merged branches are deleted automatically.
- **Conventional PR title:** The PR title becomes the squash commit title (`type(scope): description`, lowercase, imperative, max 50 chars, no period).
- **Up-to-date branch:** Your branch must be up to date with `main` and pass `quality-and-tests` before merging.

## Pull Request Requirements

To keep `vmx` secure and maintainable, the `main` branch enforces the following rules:

- **Verified signed commits:** Every commit must be cryptographically signed (GPG or SSH key verified on your GitHub account).
- **Protected release tags:** Release tags (`v*`) cannot be deleted or force-pushed.
- **Quality gates (enforced in CI):**
  - Maximum **120 lines per Go file**
  - Maximum **60 lines per Go function**
  - Clean `gofmt` and `go vet`
  - All unit and security tests pass (`go test -race ./...`)
- **English only:** Code, comments, tests, commit messages, PR descriptions, and documentation must be written in English.
- **Security focus:** Any change touching networking (`nftables`/`pasta`), actor verification, webhook handling, or VM isolation must include unit tests covering both allowed and blocked paths.

## Local Verification

Run the same checks CI runs before opening a PR:

```bash
gofmt -l .
go vet ./...
go run scripts/quality-gate.go
go test -race -p 4 ./...
```
