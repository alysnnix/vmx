package config

import (
	"os"
	"path/filepath"
	"time"
)

const (
	DefaultFirmwareURL = "https://github.com/cloud-hypervisor/rust-hypervisor-firmware/releases/download/0.5.0/hypervisor-fw"
	DefaultImageURL    = "https://cloud-images.ubuntu.com/minimal/releases/noble/release/ubuntu-24.04-minimal-cloudimg-amd64.img"

	DefaultVCPUs   = 4
	DefaultMemMB   = 2048
	DefaultDiskGB  = 10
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
	FirmwarePath string
	BaseImage    string
}

// DefaultPaths returns XDG-compliant directories for vmx assets.
func DefaultPaths() (Paths, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		base = filepath.Join(home, ".local", "share")
	}
	dataDir := filepath.Join(base, "vmx")
	imagesDir := filepath.Join(dataDir, "images")
	return Paths{
		DataDir:      dataDir,
		ImagesDir:    imagesDir,
		FirmwarePath: filepath.Join(imagesDir, "hypervisor-fw"),
		BaseImage:    filepath.Join(imagesDir, "ubuntu-24.04-base.raw"),
	}, nil
}
