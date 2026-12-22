package cidata

import "strings"

const (
	// CacheDiskSerial is how the guest finds the cache disk.
	CacheDiskSerial = "vmxcache"
	// CacheCleanMarker tells the host the guest unmounted the cache, so the
	// disk is safe to publish.
	CacheCleanMarker = "=== VMX_CACHE_CLEAN ==="

	// CacheRead mounts the cache read-only, CacheWrite lets the job fill it.
	CacheRead  = "ro"
	CacheWrite = "rw"
)

// A missing or broken cache never fails the job: it only runs without one.
const cacheReadScript = `
mkdir -p /opt/vmx/cache
if mount -o ro,noload /dev/disk/by-id/virtio-vmxcache /opt/vmx/cache; then
  export VMX_CACHE_DIR=/opt/vmx/cache VMX_CACHE_MODE=ro
fi`

// A cache more than 85% full starts over, so dependencies nobody uses any more
// do not stay in it forever.
const cacheWriteScript = `
mkdir -p /opt/vmx/cache
vmx_cache_new() { mkfs.ext4 -qF -m 0 /dev/disk/by-id/virtio-vmxcache && mount /dev/disk/by-id/virtio-vmxcache /opt/vmx/cache; }
mount /dev/disk/by-id/virtio-vmxcache /opt/vmx/cache 2>/dev/null || vmx_cache_new || true
if mountpoint -q /opt/vmx/cache; then
  resize2fs /dev/disk/by-id/virtio-vmxcache >/dev/null 2>&1 || true
  if [ "$(df --output=pcent /opt/vmx/cache | tail -n 1 | tr -dc 0-9)" -gt 85 ]; then
    umount /opt/vmx/cache && vmx_cache_new || true
  fi
fi
if mountpoint -q /opt/vmx/cache; then
  export VMX_CACHE_DIR=/opt/vmx/cache VMX_CACHE_MODE=rw
fi`

const cacheCloseScript = `
if mountpoint -q /opt/vmx/cache && umount /opt/vmx/cache; then echo "` + CacheCleanMarker + `"; fi`

// cacheScripts returns the user-data lines that go before and after the job.
func cacheScripts(mode string) (before, after string) {
	switch mode {
	case CacheRead:
		return indentScript(cacheReadScript), ""
	case CacheWrite:
		return indentScript(cacheWriteScript), indentScript(cacheCloseScript)
	}
	return "", ""
}

func indentScript(script string) string {
	return strings.ReplaceAll(script, "\n", "\n    ")[1:] + "\n"
}
