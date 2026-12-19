## Summary

<!-- Describe what this PR changes and why. -->

Closes #

## Checklist

- [ ] Opened or referenced an existing issue
- [ ] All commits are signed (verified GPG/SSH signature)
- [ ] `gofmt -l .` returns empty
- [ ] `go vet ./...` passes
- [ ] `go run scripts/quality-gate.go` passes (<= 120 lines/file, <= 60 lines/function)
- [ ] `go test -race ./...` passes (including security tests for any auth/network/isolation changes)
