// Package cache keeps one dependency cache disk per repository. Jobs attach it
// read-only; a trusted job writes to a private draft that replaces it whole.
package cache

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/alysnnix/vmx/internal/config"
)

const gib = int64(1) << 30

var (
	repoRe  = regexp.MustCompile(`^[a-z0-9_.-]+/[a-z0-9_.-]+$`)
	draftRe = regexp.MustCompile(`\.draft-(\d+)-\d+$`)
)

// Disk is the cache disk attached to one microVM. The zero value is no cache.
type Disk struct {
	Path     string
	Writable bool
	target   string
}

// Store locates the cache of one repository.
type Store struct {
	Dir, Repo string
	SizeGB    int
}

// path never maps two repositories to one file: "@" is not valid in a name.
func (s Store) path() (string, error) {
	repo := strings.ToLower(s.Repo)
	if !repoRe.MatchString(repo) {
		return "", fmt.Errorf("invalid cache repository %q", s.Repo)
	}
	return filepath.Join(s.Dir, strings.Replace(repo, "/", "@", 1)+".raw"), nil
}

// Reader returns the published cache, or no cache when there is none yet.
func (s Store) Reader() Disk {
	path, err := s.path()
	if err != nil {
		return Disk{}
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return Disk{}
	}
	return Disk{Path: path}
}

// Draft copies the published cache, or starts an empty one, for one job to
// write to. It refuses to start unless a full cache would still fit the disk.
func (s Store) Draft(ctx context.Context, jobID int64) (Disk, error) {
	target, err := s.path()
	if err != nil {
		return Disk{}, err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return Disk{}, err
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(s.Dir, &fs); err != nil {
		return Disk{}, err
	}
	size := int64(s.SizeGB) * gib
	if free := int64(fs.Bavail) * int64(fs.Bsize); free < size {
		return Disk{}, fmt.Errorf("%s has %d GiB free, a full cache needs %d", s.Dir, free/gib, s.SizeGB)
	}
	d := Disk{Path: fmt.Sprintf("%s.draft-%d-%d", target, os.Getpid(), jobID), Writable: true, target: target}
	// A cache larger than the limit is dropped, which is how it shrinks.
	if info, err := os.Stat(target); err == nil && info.Size() <= size {
		nice, err := config.Nice()
		if err != nil {
			return Disk{}, err
		}
		cp := exec.CommandContext(ctx, "nice", "-n", strconv.Itoa(nice), "cp", "--sparse=always", target, d.Path)
		if out, err := cp.CombinedOutput(); err != nil {
			d.Discard()
			return Disk{}, fmt.Errorf("copy cache: %w: %s", err, strings.TrimSpace(string(out)))
		}
	} else if err := os.WriteFile(d.Path, nil, 0o600); err != nil {
		return Disk{}, err
	}
	if err := os.Truncate(d.Path, size); err != nil {
		d.Discard()
		return Disk{}, err
	}
	return d, nil
}

// Publish replaces the cache with this draft. Running jobs keep the old one.
func (d Disk) Publish() error {
	if !d.Writable || d.target == "" {
		return fmt.Errorf("only a draft can be published")
	}
	return os.Rename(d.Path, d.target)
}

// Discard deletes a draft that was not published. It never touches the cache.
func (d Disk) Discard() {
	if d.Writable {
		_ = os.Remove(d.Path)
	}
}
