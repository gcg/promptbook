package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/fsnotify/fsnotify"
)

const defaultWatchDebounce = 150 * time.Millisecond

// PromptsChangedMsg signals that files in the prompts directory changed on disk.
type PromptsChangedMsg struct{}

// StartWatcher watches promptsDir and emits debounced PromptsChangedMsg values.
// Calling the returned stop function closes the watcher, stops the background
// goroutine, and closes the output channel.
func StartWatcher(promptsDir string, debounce time.Duration) (<-chan PromptsChangedMsg, func() error, error) {
	if debounce <= 0 {
		debounce = defaultWatchDebounce
	}
	if err := os.MkdirAll(promptsDir, 0o755); err != nil {
		return nil, nil, err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, nil, err
	}
	if err := w.Add(promptsDir); err != nil {
		_ = w.Close()
		return nil, nil, err
	}

	ch := make(chan PromptsChangedMsg, 1)
	stop := make(chan struct{})
	done := make(chan struct{})
	var stopOnce sync.Once

	go func() {
		defer close(done)
		defer close(ch)
		var timer *time.Timer
		var timerC <-chan time.Time
		defer func() {
			if timer != nil {
				timer.Stop()
			}
		}()

		for {
			select {
			case <-stop:
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
					continue
				}
				base := filepath.Base(ev.Name)
				if !strings.HasSuffix(base, ".md") || strings.HasPrefix(base, ".tmp-") {
					continue
				}
				if timer == nil {
					timer = time.NewTimer(debounce)
					timerC = timer.C
				} else {
					timer.Reset(debounce)
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			case <-timerC:
				timer = nil
				timerC = nil
				select {
				case ch <- PromptsChangedMsg{}:
				default:
				}
			}
		}
	}()

	closeFn := func() error {
		var closeErr error
		stopOnce.Do(func() {
			close(stop)
			closeErr = w.Close()
			<-done
		})
		return closeErr
	}
	return ch, closeFn, nil
}

func waitForWatch(ch <-chan PromptsChangedMsg) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

// promptsDirSig returns a cheap metadata signature of all .md files in promptsDir
// so PromptsChangedMsg can skip redundant reloads after a local TUI write.
func promptsDirSig(promptsDir string) string {
	entries, err := os.ReadDir(promptsDir)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		b.WriteString(entry.Name())
		b.WriteByte(':')
		b.WriteString(strconv.FormatInt(info.Size(), 10))
		b.WriteByte(':')
		b.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
		b.WriteByte('\n')
	}
	if b.Len() == 0 {
		return "empty"
	}
	return b.String()
}
