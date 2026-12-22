package config

import (
	"os"
	"path/filepath"
	"time"
)

const (
	DefaultFirmwareURL   = "https://github.com/cloud-hypervisor/rust-hypervisor-firmware/releases/download/0.5.0/hypervisor-fw"
	DefaultImageURL      = "https://cloud-images.ubuntu.com/minimal/releases/noble/release/ubuntu-24.04-minimal-cloudimg-amd64.img"
	DefaultRunnerVersion = "2.339.1"

	DefaultVCPUs   = 4
	DefaultMemMB   = 2048
	DefaultDiskGB  = 10
	DefaultCacheGB = 20
	DefaultTimeout = 15 * time.Minute

	GuestMAC     = "52:54:00:12:34:56"
	GuestIP      = "10.200.0.2"
	GuestCIDR    = "10.200.0.2/30"
	HostTapIP    = "10.200.0.1/30"
	HostTapGW    = "10.200.0.1"
	TapInterface = "vm0"
)

// Paths holds the local filesystem locations used by vmx.
type Paths struct {
	DataDir      string
	ImagesDir    string
	LogsDir      string
	RunsDir      string
	CacheDir     string
	FirmwarePath string
	BaseImage    string
	RunnerImage  string
}

// EffectiveImage returns the provisioned runner image if it exists,
// falling back to the stock Ubuntu base image.
func (p Paths) EffectiveImage() string {
	if info, err := os.Stat(p.RunnerImage); err == nil && !info.IsDir() && info.Size() > 0 {
		return p.RunnerImage
	}
	return p.BaseImage
}

// DefaultPaths returns where vmx keeps its files: all of them inside
// VMX_STATE_DIR when it is set, else the XDG data folder for images and logs
// and the temp folder for running jobs.
func DefaultPaths() (Paths, error) {
	state, err := stateDir()
	if err != nil {
		return Paths{}, err
	}
	if state != "" {
		return pathsIn(state, filepath.Join(state, "runs")), nil
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return pathsIn(filepath.Join(base, "vmx"), os.TempDir()), nil
}

func pathsIn(dataDir, runsDir string) Paths {
	imagesDir := filepath.Join(dataDir, "images")
	return Paths{
		DataDir:      dataDir,
		ImagesDir:    imagesDir,
		LogsDir:      filepath.Join(dataDir, "logs"),
		RunsDir:      runsDir,
		CacheDir:     filepath.Join(dataDir, "cache"),
		FirmwarePath: filepath.Join(imagesDir, "hypervisor-fw"),
		BaseImage:    filepath.Join(imagesDir, "ubuntu-24.04-base.raw"),
		RunnerImage:  filepath.Join(imagesDir, "vmx-runner-ubuntu-24.04.raw"),
	}
}
