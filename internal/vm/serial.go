package vm

import (
	"io"
	"os"
)

const maxSerialReadBytes = 2 << 20 // 2 MiB tail cap to prevent guest OOM DoS

func readBoundedTail(path string, maxBytes int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > maxBytes {
		_, _ = f.Seek(info.Size()-maxBytes, io.SeekStart)
	}
	b, _ := io.ReadAll(io.LimitReader(f, maxBytes))
	return b
}
