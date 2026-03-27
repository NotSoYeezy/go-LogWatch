package tail

import (
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/nxadm/tail"
)

type LogLine struct {
	Ts     time.Time
	Source string
	Text   string
	Tags   map[string]string
}

type Tailer struct {
	outCh  chan LogLine
	done   chan struct{}
	tails  []*tail.Tail
	mu     sync.Mutex
}

func New(bufSize int) *Tailer {
	return &Tailer{
		outCh: make(chan LogLine, bufSize),
		done:  make(chan struct{}),
	}
}

func (t *Tailer) Lines() <-chan LogLine {
	return t.outCh
}

// AddFile starts tailing a single file path with the given tags.
func (t *Tailer) AddFile(path string, tags map[string]string) error {
	tailer, err := tail.TailFile(path, tail.Config{
		Follow:    true,
		ReOpen:    true, // re-open on rotation
		MustExist: false,
		Poll:      false, // use inotify
		Logger:    tail.DiscardingLogger,
	})
	if err != nil {
		return err
	}

	t.mu.Lock()
	t.tails = append(t.tails, tailer)
	t.mu.Unlock()

	go func() {
		for {
			select {
			case <-t.done:
				tailer.Stop()
				return
			case line, ok := <-tailer.Lines:
				if !ok {
					return
				}
				if line.Err != nil {
					slog.Error("tail error", "file", path, "err", line.Err)
					continue
				}
				t.outCh <- LogLine{
					Ts:     line.Time,
					Source: path,
					Text:   line.Text,
					Tags:   tags,
				}
			}
		}
	}()

	slog.Info("tailing file", "path", path)
	return nil
}

// AddGlob expands a glob pattern and tails all matching files.
func (t *Tailer) AddGlob(pattern string, tags map[string]string) error {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		slog.Warn("no files matched glob", "pattern", pattern)
		return nil
	}
	for _, path := range matches {
		if err := t.AddFile(path, tags); err != nil {
			slog.Error("tail file", "path", path, "err", err)
		}
	}
	return nil
}

func (t *Tailer) Stop() {
	close(t.done)
}
