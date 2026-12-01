package engine

import (
	"bytes"
	"io"
	"os"
	"syscall"
)

const (
	maxTailChunkBytes   = 1 << 20 // 1 MiB
	maxPartialLineBytes = 1 << 20 // 1 MiB
)

type tailState struct {
	offset  int64
	inode   uint64
	partial string
}

// LogTailer tracks per-file byte offsets and inodes, tailing from EOF on attach
// and recovering cleanly from log truncation or rotation.
type LogTailer struct {
	files map[string]*tailState
}

// NewLogTailer creates an empty LogTailer.
func NewLogTailer() *LogTailer {
	return &LogTailer{
		files: make(map[string]*tailState),
	}
}

// Attach registers path and seeks to its current EOF if it exists.
// If the file does not exist yet, it starts at offset 0 and waits for creation.
func (t *LogTailer) Attach(path string) error {
	if _, exists := t.files[path]; exists {
		return nil
	}
	st := &tailState{}
	if info, err := os.Stat(path); err == nil {
		st.offset = info.Size()
		st.inode = fileInode(info)
	}
	t.files[path] = st
	return nil
}

// Detach stops tracking path.
func (t *LogTailer) Detach(path string) {
	delete(t.files, path)
}

// ReadNewLines reads any newly appended complete lines from path, handling
// truncation (size < offset) and rotation (inode change).
func (t *LogTailer) ReadNewLines(path string) []string {
	st, ok := t.files[path]
	if !ok {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil
	}

	ino := fileInode(info)
	size := info.Size()

	// Detect rotation (inode changed) or truncation (file shrank).
	if st.inode != 0 && ino != st.inode {
		st.offset = 0
		st.partial = ""
	} else if size < st.offset {
		st.offset = 0
		st.partial = ""
	}
	st.inode = ino

	if size == st.offset {
		return nil
	}

	if _, err := f.Seek(st.offset, io.SeekStart); err != nil {
		return nil
	}

	var lines []string
	for {
		data, err := io.ReadAll(io.LimitReader(f, maxTailChunkBytes))
		if err != nil || len(data) == 0 {
			break
		}
		st.offset += int64(len(data))

		buf := st.partial + string(data)
		st.partial = ""

		for {
			idx := bytes.IndexByte([]byte(buf), '\n')
			if idx < 0 {
				if len(buf) > maxPartialLineBytes {
					st.partial = ""
				} else {
					st.partial = buf
				}
				break
			}
			line := stringsTrimCR(buf[:idx])
			if line != "" {
				lines = append(lines, line)
			}
			buf = buf[idx+1:]
		}

		if len(data) < maxTailChunkBytes {
			break
		}
	}
	return lines
}

func stringsTrimCR(s string) string {
	if len(s) > 0 && s[len(s)-1] == '\r' {
		return s[:len(s)-1]
	}
	return s
}

func fileInode(info os.FileInfo) uint64 {
	if sys, ok := info.Sys().(*syscall.Stat_t); ok && sys != nil {
		return sys.Ino
	}
	return 0
}
