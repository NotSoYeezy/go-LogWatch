package buffer

import (
	"bufio"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"sync"
)

const maxSizeBytes = 500 * 1024 * 1024 // 500MB

// Buffer is a simple append-only NDJSON file buffer with a size cap.
// When the file exceeds maxSizeBytes, the oldest half is discarded (ring behavior).
type Buffer struct {
	path string
	mu   sync.Mutex
	file *os.File
}

func New(path string) (*Buffer, error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	return &Buffer{path: path, file: f}, nil
}

func (b *Buffer) Write(v any) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	info, err := b.file.Stat()
	if err == nil && info.Size() > maxSizeBytes {
		b.truncateHalf()
	}

	_, err = b.file.Write(data)
	return err
}

// ReadAll reads all buffered items and decodes them into the given slice pointer.
func (b *Buffer) ReadAll(dest *[]json.RawMessage) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, err := b.file.Seek(0, io.SeekStart); err != nil {
		return err
	}

	scanner := bufio.NewScanner(b.file)
	scanner.Buffer(make([]byte, 64*1024), 64*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		cp := make([]byte, len(line))
		copy(cp, line)
		*dest = append(*dest, json.RawMessage(cp))
	}
	return scanner.Err()
}

// Clear truncates the buffer file.
func (b *Buffer) Clear() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.file.Truncate(0)
}

func (b *Buffer) Close() error {
	return b.file.Close()
}

// truncateHalf removes the oldest half of the file (simple ring behavior).
func (b *Buffer) truncateHalf() {
	if _, err := b.file.Seek(0, io.SeekStart); err != nil {
		return
	}
	info, _ := b.file.Stat()
	halfPoint := info.Size() / 2

	// Seek to half-point and find the next newline
	if _, err := b.file.Seek(halfPoint, io.SeekStart); err != nil {
		return
	}
	buf := make([]byte, 4096)
	n, _ := b.file.Read(buf)
	offset := halfPoint
	for i := 0; i < n; i++ {
		if buf[i] == '\n' {
			offset = halfPoint + int64(i) + 1
			break
		}
	}

	// Read the second half
	if _, err := b.file.Seek(offset, io.SeekStart); err != nil {
		return
	}
	rest, err := io.ReadAll(b.file)
	if err != nil {
		return
	}

	// Rewrite file with only the second half
	if err := b.file.Truncate(0); err != nil {
		return
	}
	if _, err := b.file.Seek(0, io.SeekStart); err != nil {
		return
	}
	if _, err := b.file.Write(rest); err != nil {
		slog.Error("buffer ring truncate write", "err", err)
	}
}
