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
func StartWatcher(promptsDir string, debounce time.Duration) (<-chan PromptsChangedMsg, func() error, error) {
	return StartWatcherDirs([]string{promptsDir}, debounce)
}

// StartWatcherDirs watches all given directories and emits debounced PromptsChangedMsg values.
// Calling the returned stop function closes the watcher, stops the background
// goroutine, and closes the output channel.
func StartWatcherDirs(dirs []string, debounce time.Duration) (<-chan PromptsChangedMsg, func() error, error) {
	if debounce <= 0 {
		debounce = defaultWatchDebounce
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, nil, err
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			_ = w.Close()
			return nil, nil, err
		}
		if err := w.Add(dir); err != nil {
			_ = w.Close()
			return nil, nil, err
		}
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

// dirsSig returns a cheap metadata signature of all .md files across dirs
// so PromptsChangedMsg can skip redundant reloads after a local TUI write.
func dirsSig(dirs ...string) string {
	var b strings.Builder
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			b.WriteString(dir)
			b.WriteByte('/')
			b.WriteString(entry.Name())
			b.WriteByte(':')
			b.WriteString(strconv.FormatInt(info.Size(), 10))
			b.WriteByte(':')
			b.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
			b.WriteByte('\n')
		}
	}
	if b.Len() == 0 {
		return "empty"
	}
	return b.String()
}
