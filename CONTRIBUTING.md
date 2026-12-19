# Contributing to vmx

Thank you for your interest in contributing to `vmx`!

## How to Contribute

1. **Open an issue first:** Before writing code, please open an [Issue](https://github.com/alysnnix/vmx/issues/new/choose) to describe the bug, feature, or improvement you want to work on.
2. **Pull requests are open to everyone:** Anyone can open a pull request right now.
3. **Review cadence:** PRs are reviewed on a best-effort basis as the maintainer has time available. Thank you for your patience!

## Pull Request Requirements

To keep `vmx` secure and maintainable, the `main` branch enforces the following rules:

- **Verified signed commits:** Every commit must be cryptographically signed (GPG or SSH key verified on your GitHub account).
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
