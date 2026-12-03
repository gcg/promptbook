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

const (
	defaultWatchDebounce = 100 * time.Millisecond
	defaultWatchPoll     = 1 * time.Second
)

// PromptsChangedMsg signals that files in the prompts directory changed on disk.
type PromptsChangedMsg struct{}

// StartWatcher watches promptsDir and emits debounced PromptsChangedMsg values.
func StartWatcher(promptsDir string, debounce time.Duration) (<-chan PromptsChangedMsg, func() error, error) {
	return StartWatcherDirs([]string{promptsDir}, debounce)
}

// StartWatcherDirs watches all given directories and emits debounced PromptsChangedMsg values.
// It also watches parent directories and periodically re-checks directory signatures and inodes
// so git branch switches or merges that replace directories never leave the watcher stale.
// Calling the returned stop function closes the watcher, stops the background
// goroutine, and closes the output channel.
func StartWatcherDirs(dirs []string, debounce time.Duration) (<-chan PromptsChangedMsg, func() error, error) {
	return StartWatcherDirsWithPoll(dirs, debounce, defaultWatchPoll)
}

// StartWatcherDirsWithPoll is like StartWatcherDirs with an explicit fallback poll interval.
func StartWatcherDirsWithPoll(dirs []string, debounce, poll time.Duration) (<-chan PromptsChangedMsg, func() error, error) {
	if debounce <= 0 {
		debounce = defaultWatchDebounce
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, nil, err
	}

	var cleanDirs []string
	targetSet := make(map[string]struct{}, len(dirs))
	var parentDirs []string
	parentSet := make(map[string]struct{}, len(dirs))

	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		clean := filepath.Clean(dir)
		if _, dup := targetSet[clean]; dup {
			continue
		}
		if err := os.MkdirAll(clean, 0o755); err != nil {
			_ = w.Close()
			return nil, nil, err
		}
		targetSet[clean] = struct{}{}
		cleanDirs = append(cleanDirs, clean)
		parent := filepath.Dir(clean)
		if parent != "" && parent != clean {
			if _, ok := parentSet[parent]; !ok {
				parentSet[parent] = struct{}{}
				parentDirs = append(parentDirs, parent)
			}
		}
	}

	watchedInfo := make(map[string]os.FileInfo, len(cleanDirs)+len(parentDirs))
	syncWatches := func(requireTargets bool) error {
		for _, p := range parentDirs {
			info, err := os.Stat(p)
			if err != nil || !info.IsDir() {
				if _, ok := watchedInfo[p]; ok {
					_ = w.Remove(p)
					delete(watchedInfo, p)
				}
				continue
			}
			if prev, ok := watchedInfo[p]; !ok || !os.SameFile(prev, info) {
				if ok {
					_ = w.Remove(p)
				}
				if err := w.Add(p); err == nil {
					watchedInfo[p] = info
				}
			}
		}
		for _, d := range cleanDirs {
			info, err := os.Stat(d)
			if err != nil || !info.IsDir() {
				if _, ok := watchedInfo[d]; ok {
					_ = w.Remove(d)
					delete(watchedInfo, d)
				}
				continue
			}
			if prev, ok := watchedInfo[d]; !ok || !os.SameFile(prev, info) {
				if ok {
					_ = w.Remove(d)
				}
				if err := w.Add(d); err != nil {
					if requireTargets {
						return err
					}
					continue
				}
				watchedInfo[d] = info
			}
		}
		return nil
	}

	if err := syncWatches(true); err != nil {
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

		var pollC <-chan time.Time
		if poll > 0 {
			ticker := time.NewTicker(poll)
			defer ticker.Stop()
			pollC = ticker.C
		}

		lastSig := dirsSig(cleanDirs...)
		scheduleEmit := func() {
			if timer == nil {
				timer = time.NewTimer(debounce)
				timerC = timer.C
			} else {
				timer.Reset(debounce)
			}
		}
		emit := func() {
			select {
			case ch <- PromptsChangedMsg{}:
			default:
			}
		}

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
				cleanName := filepath.Clean(ev.Name)
				if _, isTargetDir := targetSet[cleanName]; isTargetDir {
					_ = syncWatches(false)
					scheduleEmit()
					continue
				}
				base := filepath.Base(cleanName)
				if !strings.HasSuffix(base, ".md") || strings.HasPrefix(base, ".tmp-") {
					continue
				}
				scheduleEmit()
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			case <-timerC:
				timer = nil
				timerC = nil
				_ = syncWatches(false)
				lastSig = dirsSig(cleanDirs...)
				emit()
			case <-pollC:
				_ = syncWatches(false)
				sig := dirsSig(cleanDirs...)
				if sig != lastSig {
					lastSig = sig
					emit()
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
