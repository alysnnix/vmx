//go:build windows

package store

import "os"

func allocatedBytes(info os.FileInfo) int64 {
	return info.Size()
}
