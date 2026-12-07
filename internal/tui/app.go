package tui

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/gcg/promptbook/internal/dispatch"
	"github.com/gcg/promptbook/internal/model"
	"github.com/gcg/promptbook/internal/store"
)

type FilterMode string
type viewMode int

const (
	FilterAll       FilterMode = "all"
	FilterTasks     FilterMode = "tasks"
	FilterPlans     FilterMode = "plans"
	FilterOpen      FilterMode = "open"
	FilterDue       FilterMode = "due"
	FilterCompleted FilterMode = "completed"
)

const (
	planBookGlyph     = "\uf02d"
	doubleClickWindow = 400 * time.Millisecond
	defaultDueTick    = 30 * time.Second
)

type DueTickMsg struct{ At time.Time }

type DispatchResultMsg struct {
	ID             string
	PrevDispatched *time.Time
	DispatchedAt   time.Time
	Result         dispatch.Result
	Err            error
	Auto           bool
}

const (
	modeList viewMode = iota
	modeViewer
	modeSearch
	modeConfirmDelete
	modeConfirmPlanStatus
	modeHelp
	modeEditor
	modeOnboarding
	modeSettings
	modeAbout
)

var (
	filterCycle    = []FilterMode{FilterAll, FilterTasks, FilterPlans, FilterOpen, FilterDue, FilterCompleted}
	sortCycle      = []model.SortMode{model.SortDefault, model.SortPriority, model.SortCreated, model.SortUpdated}
	quickPrioCycle = []model.Priority{model.PriorityNormal, model.PriorityHigh, model.PriorityLow}
)

type Model struct {
	store                  *store.Store
	loc                    store.Location
	viewer                 promptViewer
	editor                 EditorModel
	onboarding             OnboardingModel
	settings               SettingsModel
	searchInput            textinput.Model
	mode                   viewMode
	confirmReturnMode      viewMode
	confirmPlanNext        model.Status
	confirmPlanAction      string
	confirmPlanPrompt      string
	filter                 FilterMode
	sort                   model.SortMode
	searchQuery, statusMsg string
	all, visible           []model.Prompt
	cursor, width, height  int
	splitBP                int
	focusPreview           bool
	mouseDisabled          bool
	watchEnabled           bool
	watchCh                <-chan PromptsChangedMsg
	stopWatch              func() error
	lastDirSig             string
	clipWriter             io.Writer
	urlOpener              func(string) error
	issueFetcher           IssueStateFetcher
	issueStates            map[string]IssueState
	issuePending           map[string]bool
	version                string
	releaseFetcher         LatestReleaseFetcher
	latestRelease          string
	latestReleaseErr       string
	latestReleaseLoading   bool
	latestReleaseFetched   bool
	now                    func() time.Time
	dispatcher             *dispatch.Dispatcher
	dueTickInterval        time.Duration
	dispatchPending        map[string]bool
	lastClickPromptID      string
	lastClickX, lastClickY int
	lastClickAt            time.Time
}

func Run(loc store.Location, version string) error {
	var st *store.Store
	if loc.Exists {
		st = store.Open(loc.StoreDir)
	}
	m := NewModel(st, loc).WithVersion(version)
	m.watchEnabled = true
	m.startWatching()
	var finalModel tea.Model
	defer func() {
		if m.stopWatch != nil {
			_ = m.stopWatch()
		}
		if fm, ok := finalModel.(Model); ok && fm.stopWatch != nil {
			_ = fm.stopWatch()
		}
	}()
	var err error
	finalModel, err = tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

func NewModel(st *store.Store, loc store.Location) Model {
	ti := textinput.New()
	applyNativeTextInputStyles(&ti)
	ti.Placeholder, ti.CharLimit = "search prompts...", 128
	m := Model{
		store:        st,
		loc:          loc,
		viewer:       promptViewer{vp: viewport.New(60, 20), width: 60},
		searchInput:  ti,
		filter:       FilterAll,
		sort:         model.SortDefault,
		width:        80,
		height:       24,
		splitBP:      splitPaneBreakpoint,
		clipWriter:   os.Stdout,
		issueStates:  map[string]IssueState{},
		issuePending: map[string]bool{},
	}
	m.viewer.repo = resolveDefaultRepo("", loc.GitRoot)
	if !loc.Exists {
		m.mode, m.onboarding = modeOnboarding, NewOnboardingModel(loc)
		m.onboarding.SetSize(m.width, m.height)
		return m
	}
	if st != nil {
		if cfg, err := st.LoadConfig(); err == nil {
			m.splitBP, m.sort = cfg.SplitBreakpoint, cfg.DefaultSort
			m.viewer.repo = resolveDefaultRepo(cfg.IssueRepo, loc.GitRoot)
		}
	}
	m.reload()
	return m
}

func (m Model) WithClipboardWriter(w io.Writer) Model { m.clipWriter = w; return m }
func (m Model) WithURLOpener(fn func(string) error) Model {
	m.urlOpener = fn
	return m
}

func (m Model) WithIssueStateFetcher(fn IssueStateFetcher) Model {
	m.issueFetcher = fn
	return m
}

func (m Model) WithVersion(v string) Model {
	m.version = v
	return m
}

func (m Model) WithReleaseFetcher(fn LatestReleaseFetcher) Model {
	m.releaseFetcher = fn
	return m
}

func (m Model) WithClock(fn func() time.Time) Model {
	m.now = fn
	return m
}

func (m Model) WithDispatcher(d *dispatch.Dispatcher) Model {
	m.dispatcher = d
	return m
}

func (m Model) activeDispatcher() *dispatch.Dispatcher {
	if m.dispatcher != nil {
		return m.dispatcher
	}
	return dispatch.NewDefault()
}

func scheduleDueTick(d time.Duration) tea.Cmd {
	if d <= 0 {
		d = defaultDueTick
	}
	return tea.Tick(d, func(t time.Time) tea.Msg { return DueTickMsg{At: t} })
}

func (m Model) nowTime() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func (m *Model) resetClickTracking() {
	m.lastClickPromptID = ""
	m.lastClickAt = time.Time{}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(waitForWatch(m.watchCh), scheduleDueTick(m.dueTickInterval))
}
func (m Model) IsSplitPane() bool              { return m.width >= m.splitBP }
func (m Model) IsPreviewFocused() bool         { return m.focusPreview }
func (m Model) InViewer() bool                 { return m.mode == modeViewer }
func (m Model) InEditor() bool                 { return m.mode == modeEditor }
func (m Model) InOnboarding() bool             { return m.mode == modeOnboarding }
func (m Model) InSettings() bool               { return m.mode == modeSettings }
func (m Model) InAbout() bool                  { return m.mode == modeAbout }
func (m Model) SortMode() model.SortMode       { return m.sort }
func (m Model) ViewerWidth() int               { return m.viewer.width }
func (m Model) VisiblePrompts() []model.Prompt { return append([]model.Prompt(nil), m.visible...) }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if rm, ok := msg.(LatestReleaseMsg); ok {
		m.latestReleaseLoading = false
		m.latestReleaseFetched = true
		if rm.Err != nil {
			m.latestReleaseErr = rm.Err.Error()
		} else {
			m.latestRelease = rm.Tag
			m.latestReleaseErr = ""
		}
		return m, nil
	}
	if im, ok := msg.(IssueStateMsg); ok {
		if m.issuePending != nil {
			delete(m.issuePending, im.URL)
		}
		if m.issueStates != nil {
			m.issueStates[im.URL] = im.State
		}
		m.syncViewer()
		return m, nil
	}
	next, cmd := m.updateCore(msg)
	nm, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	if fetchCmd := nm.maybeFetchIssueState(); fetchCmd != nil {
		if cmd == nil {
			return nm, fetchCmd
		}
		return nm, tea.Batch(cmd, fetchCmd)
	}
	return nm, cmd
}

func (m Model) updateCore(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case PromptsChangedMsg:
		if m.store != nil && m.mode != modeOnboarding {
			sig := dirsSig(m.store.PromptsDir(), m.store.PlansDir())
			if sig == "" || sig != m.lastDirSig {
				m.reload()
				if m.mode == modeEditor {
					m.editor.checkExternalChange(m.all)
				}
			}
		}
		return m, waitForWatch(m.watchCh)
	case DueTickMsg:
		cmd := m.autoDispatchDue(msg.At)
		return m, tea.Batch(cmd, scheduleDueTick(m.dueTickInterval))
	case DispatchResultMsg:
		m.handleDispatchResult(msg)
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resetClickTracking()
		if m.mode == modeEditor {
			m.editor.SetSize(m.width, m.height)
		}
		m.onboarding.SetSize(m.width, m.height)
		m.settings.SetSize(m.width, m.height)
		m.resizeViewer()
		m.syncViewer()
	case tea.MouseMsg:
		return m.updateMouse(msg)
	case tea.KeyMsg:
		k := msg.String()
		if k == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeOnboarding:
			if k == "q" {
				return m, tea.Quit
			}
			if storeDir, ws, gitIgnore, ok := m.onboarding.Update(msg); ok {
				st, err := store.Init(storeDir, gitIgnore)
				if err != nil {
					m.onboarding.errMsg = err.Error()
					return m, nil
				}
				m.store, m.loc.StoreDir, m.loc.WorkspaceDir, m.loc.Exists = st, storeDir, ws, true
				m.mode, m.statusMsg = modeList, "✓ Initialized "+filepath.Base(ws)
				m.reload()
				if m.watchEnabled {
					m.startWatching()
					return m, waitForWatch(m.watchCh)
				}
			}
			return m, nil
		case modeEditor:
			saved, done, cmd := m.editor.Update(msg)
			if saved != nil && m.store != nil {
				if err := m.store.Save(saved); err != nil {
					m.editor.errMsg = "save failed: " + err.Error()
					return m, nil
				}
				m.mode, m.statusMsg = modeList, "✓ Saved "+saved.ID
				m.resizeViewer()
				m.reload()
				return m, nil
			}
			if done {
				m.mode = modeList
				m.resizeViewer()
				m.syncViewer()
			}
			return m, cmd
		case modeSettings:
			saved, cancelled, cmd := m.settings.Update(msg)
			if saved {
				m.splitBP, m.sort, m.mode, m.statusMsg = m.settings.cfg.SplitBreakpoint, m.settings.cfg.DefaultSort, modeList, "✓ Settings saved"
				m.viewer.repo = resolveDefaultRepo(m.settings.cfg.IssueRepo, m.loc.GitRoot)
				m.viewer.rendered = false
				m.resizeViewer()
				m.rebuildVisible()
				return m, nil
			}
			if cancelled {
				m.mode = modeList
				return m, nil
			}
			return m, cmd
		case modeSearch:
			if k == "enter" || k == "esc" {
				if k == "esc" {
					m.searchInput.SetValue("")
				}
				m.searchQuery, m.mode = strings.TrimSpace(m.searchInput.Value()), modeList
				m.searchInput.Blur()
				m.rebuildVisible()
				return m, nil
			}
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			m.searchQuery = strings.TrimSpace(m.searchInput.Value())
			m.rebuildVisible()
			return m, cmd
		case modeConfirmDelete:
			if strings.EqualFold(k, "y") {
				if p := m.selectedPrompt(); p != nil {
					if err := m.store.Delete(p.ID); err != nil {
						m.statusMsg = "delete failed: " + err.Error()
					} else {
						m.statusMsg = "✓ Deleted " + p.ID
						m.reload()
					}
				}
			}
			if strings.EqualFold(k, "y") || strings.EqualFold(k, "n") || k == "esc" {
				m.mode = modeList
			}
		case modeConfirmPlanStatus:
			if strings.EqualFold(k, "y") || strings.EqualFold(k, "n") || k == "esc" {
				m.mode = m.confirmReturnMode
				if strings.EqualFold(k, "y") {
					m.applyStatusChange(m.confirmPlanNext, m.confirmPlanAction)
				}
			}
		case modeHelp:
			if k == "?" || k == "esc" || k == "q" || k == "enter" {
				m.mode = modeList
			}
		case modeAbout:
			m.statusMsg = ""
			switch k {
			case "a", "esc", "q":
				m.mode = modeList
			case "o", "enter":
				m.openURL(aboutWebsiteURL, "website")
			case "r":
				return m, m.fetchLatestRelease(true)
			}
		case modeViewer:
			m.statusMsg = ""
			if k == "esc" || k == "q" {
				m.mode = modeList
				m.resizeViewer()
				m.syncViewer()
				return m, nil
			}
			return m.updateViewerKeys(msg)
		default:
			return m.updateList(msg)
		}
	default:
		switch m.mode {
		case modeSearch:
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			return m, cmd
		case modeEditor:
			return m, m.editor.UpdateMsg(msg)
		case modeSettings:
			return m, m.settings.UpdateMsg(msg)
		}
	}
	return m, nil
}

func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
		return m.updateMouseLeftClick(msg)
	}
	if msg.Button != tea.MouseButtonWheelUp && msg.Button != tea.MouseButtonWheelDown {
		return m, nil
	}
	switch m.mode {
	case modeViewer:
		var cmd tea.Cmd
		m.viewer.vp, cmd = m.viewer.vp.Update(msg)
		return m, cmd
	case modeList:
		m.resetClickTracking()
		if m.IsSplitPane() {
			leftW, _ := m.splitWidths()
			if msg.X > leftW {
				var cmd tea.Cmd
				m.viewer.vp, cmd = m.viewer.vp.Update(msg)
				return m, cmd
			}
		}
		if msg.Button == tea.MouseButtonWheelDown {
			m.cursor = min(m.cursor+1, max(0, len(m.visible)-1))
		} else {
			m.cursor = max(0, m.cursor-1)
		}
		m.syncViewer()
	}
	return m, nil
}

func (m Model) hitPreviewID(clickX, paneX, paneW int) bool {
	if m.selectedPrompt() == nil {
		return false
	}
	title, meta := m.previewTitle()
	startX, endX, ok := topBorderRightMetaBounds(title, meta, paneW)
	if !ok {
		return false
	}
	relX := clickX - paneX
	return relX >= startX && relX <= endX
}

func (m Model) updateMouseLeftClick(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if (m.mode != modeList && m.mode != modeViewer) || m.width < minTermWidth || m.height < minTermHeight {
		return m, nil
	}
	if m.mode == modeViewer {
		if msg.Y == 0 && m.hitPreviewID(msg.X, 0, m.width) {
			return m, m.copySelectedID()
		}
		return m, nil
	}
	paneH := max(4, m.height-1)
	if msg.Y < 0 || msg.Y >= paneH {
		m.resetClickTracking()
		return m, nil
	}
	if m.IsSplitPane() {
		leftW, rightW := m.splitWidths()
		if msg.X > leftW && msg.X < m.width {
			m.resetClickTracking()
			if m.selectedPrompt() != nil {
				m.focusPreview = true
				if msg.Y == 0 && m.hitPreviewID(msg.X, leftW+1, rightW) {
					return m, m.copySelectedID()
				}
			}
			return m, nil
		}
		if msg.X < 0 || msg.X >= leftW {
			m.resetClickTracking()
			return m, nil
		}
		m.focusPreview = false
		if msg.X <= 0 || msg.X >= leftW-1 {
			m.resetClickTracking()
			return m, nil
		}
		now := m.nowTime()
		withinWindow := !m.lastClickAt.IsZero() && now.Sub(m.lastClickAt) <= doubleClickWindow
		if withinWindow && msg.X == m.lastClickX && msg.Y == m.lastClickY && m.lastClickPromptID != "" {
			if sel := m.selectedPrompt(); sel != nil && sel.ID == m.lastClickPromptID {
				m.statusMsg = ""
				m.openSelectedViewer()
				return m, nil
			}
		}
		idx, ok := m.listRowAtY(msg.Y)
		if !ok {
			m.resetClickTracking()
			return m, nil
		}
		clickedID := m.visible[idx].ID
		if withinWindow && clickedID == m.lastClickPromptID {
			m.statusMsg = ""
			m.cursor = idx
			m.openSelectedViewer()
			return m, nil
		}
		m.statusMsg = ""
		m.cursor = idx
		m.syncViewer()
		m.lastClickPromptID = clickedID
		m.lastClickX, m.lastClickY = msg.X, msg.Y
		m.lastClickAt = now
		return m, nil
	}
	if msg.X <= 0 || msg.X >= m.width-1 {
		m.resetClickTracking()
		return m, nil
	}
	if idx, ok := m.listRowAtY(msg.Y); ok {
		m.statusMsg = ""
		m.cursor = idx
		m.openSelectedViewer()
	} else {
		m.resetClickTracking()
	}
	return m, nil
}

func (m *Model) openSelectedViewer() {
	m.resetClickTracking()
	if m.selectedPrompt() == nil {
		return
	}
	m.mode = modeViewer
	m.resizeViewer()
	m.syncViewer()
}

func (m Model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.resetClickTracking()
	m.statusMsg = ""
	k := msg.String()
	if m.focusPreview && m.IsSplitPane() {
		switch k {
		case "q":
			return m, tea.Quit
		case "esc", "tab":
			m.focusPreview = false
			return m, nil
		case "enter":
			m.openSelectedViewer()
			return m, nil
		}
		return m.updateViewerKeys(msg)
	}
	switch k {
	case "q":
		return m, tea.Quit
	case "tab":
		if m.IsSplitPane() && m.selectedPrompt() != nil {
			m.focusPreview = true
		}
	case "j", "down", "k", "up":
		if k == "j" || k == "down" {
			m.cursor = min(m.cursor+1, max(0, len(m.visible)-1))
		} else {
			m.cursor = max(0, m.cursor-1)
		}
		m.syncViewer()
	case "enter":
		m.openSelectedViewer()
	case "esc":
		if m.searchQuery != "" {
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.rebuildVisible()
		}
	case " ":
		m.toggleDone()
	case "p":
		m.cyclePriority()
	case "y":
		return m, m.copySelected()
	case "i", "Y":
		return m, m.copySelectedID()
	case "m":
		return m, m.toggleMouse()
	case "x":
		return m, m.dispatchSelected()
	case "n", "e":
		var target *model.Prompt
		if k == "e" {
			if target = m.selectedPrompt(); target == nil {
				return m, nil
			}
		}
		m.editor, m.mode = NewEditorModel(target, m.width, m.height), modeEditor
		return m, textinput.Blink
	case ",":
		m.settings, m.mode = NewSettingsModel(m.store), modeSettings
		m.settings.SetSize(m.width, m.height)
	case "d":
		if m.selectedPrompt() != nil {
			m.mode = modeConfirmDelete
		}
	case "f", "s":
		if k == "f" {
			m.filter = cycleNext(filterCycle, m.filter)
		} else {
			m.sort = cycleNext(sortCycle, m.sort)
		}
		m.rebuildVisible()
	case "/":
		m.mode = modeSearch
		m.searchInput.Focus()
		return m, textinput.Blink
	case "r":
		return m, m.refresh()
	case "a":
		m.mode = modeAbout
		return m, m.fetchLatestRelease(false)
	case "?":
		m.mode = modeHelp
	}
	return m, nil
}

func (m Model) updateViewerKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case " ":
		m.toggleDone()
		return m, nil
	case "p":
		m.cyclePriority()
		return m, nil
	case "y":
		return m, m.copySelected()
	case "i", "Y":
		return m, m.copySelectedID()
	case "m":
		return m, m.toggleMouse()
	case "x":
		return m, m.dispatchSelected()
	case "o":
		m.openSelectedIssue()
		return m, nil
	case "e":
		if target := m.selectedPrompt(); target != nil {
			m.editor, m.mode = NewEditorModel(target, m.width, m.height), modeEditor
			return m, textinput.Blink
		}
		return m, nil
	case "g":
		m.viewer.vp.GotoTop()
		return m, nil
	case "G":
		m.viewer.vp.GotoBottom()
		return m, nil
	case "r":
		return m, m.refresh()
	}
	var cmd tea.Cmd
	m.viewer.vp, cmd = m.viewer.vp.Update(msg)
	return m, cmd
}

func (m *Model) startWatching() {
	if m.store == nil || m.watchCh != nil {
		return
	}
	ch, stop, err := StartWatcherDirs([]string{m.store.PromptsDir(), m.store.PlansDir()}, defaultWatchDebounce)
	if err != nil {
		return
	}
	m.watchCh, m.stopWatch = ch, stop
}

func (m *Model) reload() {
	if m.store != nil {
		m.lastDirSig = dirsSig(m.store.PromptsDir(), m.store.PlansDir())
		var warns []error
		if m.all, warns = m.store.List(); len(warns) > 0 {
			m.statusMsg = fmt.Sprintf("%d prompt file warning(s)", len(warns))
		}
	}
	m.rebuildVisible()
}

func (m *Model) refresh() tea.Cmd {
	m.statusMsg = ""
	m.viewer.rendered = false
	m.reload()
	if m.statusMsg == "" {
		m.statusMsg = "✓ Refreshed"
	}
	if m.watchEnabled && m.watchCh == nil && m.store != nil {
		m.startWatching()
		return waitForWatch(m.watchCh)
	}
	return nil
}

func (m *Model) rebuildVisible() {
	selectedID := ""
	if p := m.selectedPrompt(); p != nil {
		selectedID = p.ID
	}
	q, filtered := strings.ToLower(m.searchQuery), make([]model.Prompt, 0, len(m.all))
	for _, p := range m.all {
		matchFilter := false
		switch m.filter {
		case FilterAll:
			matchFilter = true
		case FilterTasks:
			matchFilter = !p.IsPlan()
		case FilterPlans:
			matchFilter = p.IsPlan()
		case FilterOpen:
			matchFilter = p.IsOpen()
		case FilterDue:
			matchFilter = p.Due != nil
		case FilterCompleted:
			matchFilter = p.IsDone()
		}
		if matchFilter && (q == "" || matchesSearch(p, q)) {
			filtered = append(filtered, p)
		}
	}
	model.SortPrompts(filtered, m.sort, time.Now())
	m.visible, m.cursor = filtered, min(m.cursor, max(0, len(filtered)-1))
	for i, p := range m.visible {
		if selectedID != "" && p.ID == selectedID {
			m.cursor = i
			break
		}
	}
	m.syncViewer()
}

func (m *Model) toggleDone() {
	p := m.selectedPrompt()
	if p == nil || m.store == nil {
		return
	}
	if p.IsPlan() {
		m.confirmReturnMode = m.mode
		switch p.Status {
		case model.StatusPending:
			m.confirmPlanNext, m.confirmPlanAction = model.StatusActive, "activated"
			m.confirmPlanPrompt = "Move plan to active manually? [y/N]"
		case model.StatusDone:
			m.confirmPlanNext, m.confirmPlanAction = model.StatusActive, "reopened"
			m.confirmPlanPrompt = "Reopen plan to active manually? [y/N]"
		default:
			m.confirmPlanNext, m.confirmPlanAction = model.StatusDone, "completed"
			m.confirmPlanPrompt = "Mark plan done manually? [y/N]"
		}
		m.mode = modeConfirmPlanStatus
		return
	}
	nextStatus, action := model.StatusDone, "completed"
	if p.IsDone() {
		nextStatus, action = model.StatusOpen, "reopened"
	}
	m.applyStatusChange(nextStatus, action)
}

func (m *Model) applyStatusChange(nextStatus model.Status, action string) {
	p := m.selectedPrompt()
	if p == nil || m.store == nil {
		return
	}
	updated := *p
	updated.Status = nextStatus
	if nextStatus == model.StatusOpen || nextStatus == model.StatusActive {
		updated.ClearDispatched()
	}
	updated.AppendHistory("user", action, "", time.Now().UTC())
	if err := m.store.Save(&updated); err != nil {
		m.statusMsg = "save failed: " + err.Error()
		return
	}
	m.reload()
}

func (m *Model) cyclePriority() {
	p := m.selectedPrompt()
	if p == nil || m.store == nil {
		return
	}
	updated := *p
	cur := updated.Priority
	if cur == "" {
		cur = model.PriorityNormal
	}
	next := cycleNext(quickPrioCycle, cur)
	updated.Priority = next
	updated.AppendHistory("user", "updated", "priority -> "+string(next), time.Now().UTC())
	if err := m.store.Save(&updated); err != nil {
		m.statusMsg = "save failed: " + err.Error()
		return
	}
	m.statusMsg = "✓ Priority: " + string(next)
	m.reload()
}

func (m *Model) copyText(text, toast string) tea.Cmd {
	w := m.clipWriter
	if w == nil {
		w = os.Stdout
	}
	m.statusMsg = toast
	return defaultCopyClipboard(w, text)
}

func (m *Model) copySelected() tea.Cmd {
	p := m.selectedPrompt()
	if p == nil {
		return nil
	}
	return m.copyText(formatPromptClipboard(*p), "✓ Copied to clipboard")
}

func (m *Model) copySelectedID() tea.Cmd {
	p := m.selectedPrompt()
	if p == nil || strings.TrimSpace(p.ID) == "" {
		return nil
	}
	return m.copyText(p.ID, "✓ Copied ID: "+p.ID)
}

func (m *Model) toggleMouse() tea.Cmd {
	m.mouseDisabled = !m.mouseDisabled
	if m.mouseDisabled {
		m.statusMsg = "✓ Mouse text selection enabled (m to restore clicks)"
		return tea.DisableMouse
	}
	m.statusMsg = "✓ Mouse clicks & scroll enabled"
	return tea.EnableMouseCellMotion
}

func (m *Model) openSelectedIssue() {
	p := m.selectedPrompt()
	if p == nil || strings.TrimSpace(p.Issue) == "" {
		return
	}
	m.openURL(p.Issue, "issue")
}

func (m *Model) openURL(rawURL, label string) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return
	}
	opener := m.urlOpener
	if opener == nil {
		opener = defaultOpenURL
	}
	if err := opener(u.String()); err != nil {
		m.statusMsg = "open failed: " + err.Error()
		return
	}
	m.statusMsg = "✓ Opened " + label
}

func (m *Model) fetchLatestRelease(force bool) tea.Cmd {
	if m.latestReleaseLoading {
		return nil
	}
	if !force && m.latestReleaseFetched {
		return nil
	}
	m.latestReleaseLoading = true
	m.latestReleaseErr = ""
	fetcher := m.releaseFetcher
	if fetcher == nil {
		fetcher = defaultLatestReleaseFetcher()
	}
	return func() tea.Msg {
		tag, err := fetcher(context.Background())
		return LatestReleaseMsg{Tag: tag, Err: err}
	}
}

func defaultOpenURL(rawURL string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", rawURL).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", rawURL).Start()
	default:
		return exec.Command("xdg-open", rawURL).Start()
	}
}

func (m *Model) selectedPrompt() *model.Prompt {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return nil
	}
	p := m.visible[m.cursor]
	return &p
}

func (m *Model) syncViewer() {
	if m.IsSplitPane() || m.mode == modeViewer {
		p := m.selectedPrompt()
		var st IssueState
		if p != nil && m.issueStates != nil {
			st = m.issueStates[strings.TrimSpace(p.Issue)]
		}
		m.viewer.setPrompt(p, st)
	}
}

func (m *Model) maybeFetchIssueState() tea.Cmd {
	if !m.IsSplitPane() && m.mode != modeViewer {
		return nil
	}
	p := m.selectedPrompt()
	if p == nil {
		return nil
	}
	issueURL := strings.TrimSpace(p.Issue)
	if _, _, _, ok := ParseGitHubIssueURL(issueURL); !ok {
		return nil
	}
	if m.issueStates != nil {
		if _, cached := m.issueStates[issueURL]; cached {
			return nil
		}
	}
	if m.issuePending != nil && m.issuePending[issueURL] {
		return nil
	}
	if m.issuePending != nil {
		m.issuePending[issueURL] = true
	}
	fetcher := m.issueFetcher
	if fetcher == nil {
		fetcher = defaultIssueStateFetcher()
	}
	return func() tea.Msg {
		return IssueStateMsg{URL: issueURL, State: fetcher(context.Background(), issueURL)}
	}
}

func (m Model) splitWidths() (int, int) {
	leftW := max(38, m.width*42/100)
	rightW := max(24, m.width-leftW-1)
	return leftW, rightW
}

func (m *Model) resizeViewer() {
	paneH := max(4, m.height-1)
	if m.IsSplitPane() && m.mode != modeViewer {
		_, rightW := m.splitWidths()
		m.viewer.setSize(max(16, rightW-4), max(4, paneH-2))
		return
	}
	m.viewer.setSize(max(16, m.width-4), max(4, paneH-2))
}

func (m Model) progressCounts() (done, total int) {
	for _, p := range m.all {
		if p.Status == model.StatusDone {
			done++
		}
	}
	return done, len(m.all)
}

func (m Model) promptsTitle() string {
	repo := filepath.Base(m.loc.WorkspaceDir)
	if repo == "" || repo == "." || repo == "/" {
		return styleAccent.Render("promptbook")
	}
	return styleAccent.Render("promptbook") + " " + styleMuted.Render("· "+repo)
}

func (m Model) previewTitle() (string, string) {
	if p := m.selectedPrompt(); p != nil {
		return styleRowSelected.Render(p.Title), m.viewer.scrollMeta(p.ID)
	}
	return styleMuted.Render("Preview"), ""
}

func (m Model) View() string {
	if m.width < minTermWidth || m.height < minTermHeight {
		msg := fmt.Sprintf("Terminal too small (%d×%d)\nMinimum size: %d×%d", m.width, m.height, minTermWidth, minTermHeight)
		return lipgloss.Place(max(1, m.width), max(1, m.height), lipgloss.Center, lipgloss.Center, styleMuted.Render(msg))
	}

	paneH := max(4, m.height-1)
	var body string
	switch m.mode {
	case modeOnboarding:
		body = m.onboarding.View()
	case modeEditor:
		body = m.editor.View()
	case modeSettings:
		body = m.settings.View()
	case modeAbout:
		body = renderAboutPopup(m.version, m.latestRelease, m.latestReleaseLoading, m.latestReleaseErr, m.width, paneH)
	case modeHelp:
		helpBody := strings.Join([]string{
			styleSection.Render("NAVIGATION"),
			"  j/k, ↑/↓   move selection or scroll viewer (mouse wheel supported)",
			"  click      select item (or open in narrow); double-click opens viewer",
			"  g / G      jump to top / bottom of viewer",
			"  tab        switch active pane (split-pane)",
			"  enter      open full-screen scrollable viewer",
			"  esc        back to list or clear search",
			"",
			styleSection.Render("ACTIONS"),
			"  n / e      new prompt / edit selected prompt",
			"  space      toggle open / completed",
			"  p          cycle priority (" + priorityDot(model.PriorityHigh) + " high  " + priorityDot(model.PriorityNormal) + " normal  " + priorityDot(model.PriorityLow) + " low)",
			"  y          copy prompt body to clipboard",
			"  i / Y      copy prompt/plan ID to clipboard (or click ID in header)",
			"  x          dispatch selected prompt to agent (Rex/tmux)",
			"  o          open linked GitHub issue in browser (viewer)",
			"  d          delete selected prompt",
			"",
			styleSection.Render("VIEW"),
			"  f / s      cycle filter / sort",
			"  /          live search across title, body, agent, id",
			"  r          refresh prompts and plans from disk",
			"  m          toggle mouse capture (enables native drag-select)",
			"  ,          settings (git tracking, breakpoint, sort)",
			"  a          about (version, latest release, website)",
			"  ? / q      toggle help / quit",
		}, "\n")
		body = renderTitledPane(styleAccent.Render("Keybindings"), styleMuted.Render("? or esc to close"), helpBody, m.width, paneH, true)
	case modeViewer:
		title, meta := m.previewTitle()
		body = renderTitledPane(title, meta, m.viewer.vp.View(), m.width, paneH, true)
	default:
		if m.mode == modeConfirmPlanStatus && m.confirmReturnMode == modeViewer {
			title, meta := m.previewTitle()
			body = renderTitledPane(title, meta, m.viewer.vp.View(), m.width, paneH, true)
			break
		}
		done, total := m.progressCounts()
		prog := renderProgressBar(done, total)
		if m.IsSplitPane() {
			leftW, rightW := m.splitWidths()
			pTitle, pMeta := m.previewTitle()
			leftPane := renderTitledPane(m.promptsTitle(), prog, m.renderList(leftW-4, paneH-2), leftW, paneH, !m.focusPreview)
			rightPane := renderTitledPane(pTitle, pMeta, m.viewer.vp.View(), rightW, paneH, m.focusPreview)
			body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
		} else {
			body = renderTitledPane(m.promptsTitle(), prog, m.renderList(m.width-4, paneH-2), m.width, paneH, true)
		}
	}
	return body + "\n" + m.renderFooter()
}

type listEntry struct {
	promptIdx int
	label     string
}

func (m Model) visibleListEntries(listH int) []listEntry {
	if len(m.visible) == 0 {
		return nil
	}
	openCount, doneCount := 0, 0
	for _, p := range m.visible {
		if p.Status == model.StatusDone {
			doneCount++
		} else {
			openCount++
		}
	}
	entries, cursorLine := make([]listEntry, 0, len(m.visible)+4), 0
	var lastDone bool
	for i, p := range m.visible {
		isDone := p.IsDone()
		if i == 0 || isDone != lastDone {
			if i > 0 {
				entries = append(entries, listEntry{promptIdx: -1})
			}
			label := fmt.Sprintf("OPEN (%d)", openCount)
			if isDone {
				label = fmt.Sprintf("COMPLETED (%d)", doneCount)
			}
			entries, lastDone = append(entries, listEntry{promptIdx: -1, label: label}), isDone
		}
		if i == m.cursor {
			cursorLine = len(entries)
		}
		entries = append(entries, listEntry{promptIdx: i})
	}
	if listH > 0 && len(entries) > listH {
		start := min(max(0, cursorLine-listH/2), len(entries)-listH)
		entries = entries[start : start+listH]
	}
	return entries
}

func (m Model) listRowAtY(y int) (int, bool) {
	const listStartY = 3 // Y=0 top border, Y=1 filter/sort header, Y=2 blank line
	paneH := max(4, m.height-1)
	if y < listStartY || y >= paneH-1 {
		return -1, false
	}
	listH := max(1, (paneH-2)-2)
	entries := m.visibleListEntries(listH)
	idx := y - listStartY
	if idx < 0 || idx >= len(entries) || entries[idx].promptIdx < 0 {
		return -1, false
	}
	return entries[idx].promptIdx, true
}

func (m Model) renderList(width, height int) string {
	sub := styleMuted.Render("filter:") + styleCyan.Render(string(m.filter)) +
		"  " + styleMuted.Render("sort:") + styleCyan.Render(string(m.sort))
	if m.searchQuery != "" {
		sub += "  " + styleAccent.Render("/"+m.searchQuery)
	}
	headerLines := []string{sub, ""}
	listH := max(1, height-len(headerLines))

	if len(m.visible) == 0 {
		msg := "No prompts match the current filter."
		if len(m.all) == 0 {
			msg = "No prompts yet — press n to create one."
		}
		return strings.Join(append(headerLines, styleMuted.Render(msg)), "\n")
	}

	entries := m.visibleListEntries(listH)
	lines, now := make([]string, 0, len(entries)), time.Now()
	for _, e := range entries {
		if e.promptIdx < 0 {
			if e.label == "" {
				lines = append(lines, "")
			} else {
				lines = append(lines, styleSection.Render(e.label))
			}
			continue
		}
		lines = append(lines, m.renderRow(m.visible[e.promptIdx], e.promptIdx == m.cursor, width, now))
	}
	return strings.Join(append(headerLines, lines...), "\n")
}

func (m Model) renderRow(p model.Prompt, selected bool, width int, now time.Time) string {
	selMark := " "
	if selected {
		selMark = styleAccent.Render("▎")
	}
	statusGlyph := styleMuted.Render("○")
	if p.IsPlan() {
		switch p.Status {
		case model.StatusActive:
			statusGlyph = styleAccent.Render(planBookGlyph)
		case model.StatusDone:
			statusGlyph = styleSuccess.Render(planBookGlyph)
		default:
			statusGlyph = styleMuted.Render(planBookGlyph)
		}
	} else if p.IsDone() {
		statusGlyph = styleSuccess.Render("✓")
	}
	dot := priorityDot(p.Priority)
	prefix := selMark + statusGlyph + " " + dot + " "
	prefixW := lipgloss.Width(prefix) // 5 cols: ▎○ ●

	var agentStr, dueStr string
	if p.Agent != "" {
		if p.Status == model.StatusDone && !selected {
			agentStr = styleRowDone.Render("@" + p.Agent)
		} else {
			agentStr = styleCyan.Render("@" + p.Agent)
		}
	}
	if db := dueBadge(p.Due, p.Status, now); db != "" {
		if p.AutoFire && p.IsOpen() && p.DispatchedAt == nil {
			dueStr = styleAccent.Render("⚡") + " " + db
		} else {
			dueStr = db
		}
	}

	// Build right-aligned metadata while keeping at least 12 cols for the title.
	buildMeta := func(a, d string) string {
		if a != "" && d != "" {
			return a + "  " + d
		}
		return a + d
	}
	meta := buildMeta(agentStr, dueStr)
	metaW := lipgloss.Width(meta)
	minTitle := 12
	if width > 0 && prefixW+minTitle+2+metaW > width && dueStr != "" {
		meta = agentStr
		metaW = lipgloss.Width(meta)
	}
	if width > 0 && prefixW+minTitle+2+metaW > width {
		meta, metaW = "", 0
	}

	availTitle := width - prefixW
	if metaW > 0 {
		availTitle -= metaW + 2
	}
	title := p.Title
	if availTitle > 1 && lipgloss.Width(title) > availTitle {
		title = ansi.Truncate(title, availTitle, "…")
	}
	titleRendered := title
	switch {
	case selected:
		titleRendered = styleRowSelected.Render(title)
	case p.Status == model.StatusDone:
		titleRendered = styleRowDone.Render(title)
	default:
		titleRendered = styleRow.Render(title)
	}

	if metaW == 0 {
		return prefix + titleRendered
	}
	gap := max(2, width-prefixW-lipgloss.Width(titleRendered)-metaW)
	return prefix + titleRendered + strings.Repeat(" ", gap) + meta
}

func hintPair(k, label string) string {
	return styleFooterKey.Render(k) + " " + styleFooter.Render(label)
}

func (m Model) renderFooter() string {
	switch m.mode {
	case modeSearch:
		return " " + styleAccent.Render("/") + " " + m.searchInput.View() + "  " + styleFooter.Render("(enter apply · esc clear)")
	case modeConfirmDelete:
		if p := m.selectedPrompt(); p != nil {
			return " " + styleDanger.Render(fmt.Sprintf("Delete %q? [y/N]", p.Title))
		}
	case modeConfirmPlanStatus:
		return " " + styleWarn.Render(m.confirmPlanPrompt)
	case modeOnboarding:
		return " " + strings.Join([]string{hintPair("j/k", "select"), hintPair("␣", "toggle"), hintPair("enter", "init"), hintPair("q", "quit")}, "  ")
	case modeEditor:
		return " " + strings.Join([]string{hintPair("tab", "next"), hintPair("ctrl+p", "preview"), hintPair("ctrl+s", "save"), hintPair("esc", "cancel")}, "  ")
	case modeSettings:
		return " " + strings.Join([]string{hintPair("j/k", "move"), hintPair("␣/←/→", "adjust"), hintPair("enter", "save"), hintPair("esc", "back")}, "  ")
	case modeHelp:
		return " " + styleFooter.Render("press ? or esc to close help")
	case modeAbout:
		hints := strings.Join([]string{hintPair("o", "website"), hintPair("r", "refresh"), hintPair("esc", "close")}, "  ")
		if m.statusMsg != "" {
			toast := styleFooter.Render(m.statusMsg)
			switch {
			case strings.HasPrefix(m.statusMsg, "✓"):
				toast = styleSuccess.Render(m.statusMsg)
			case strings.Contains(strings.ToLower(m.statusMsg), "failed") || strings.Contains(strings.ToLower(m.statusMsg), "error"):
				toast = styleDanger.Render(m.statusMsg)
			}
			return " " + ansi.Truncate(toast+styleMuted.Render(" │ ")+hints, max(1, m.width-2), "…")
		}
		return " " + ansi.Truncate(hints, max(1, m.width-2), "…")
	}

	var hints []string
	switch {
	case m.mode == modeViewer:
		hints = []string{
			hintPair("j/k", "scroll"),
			hintPair("g/G", "top/end"),
			hintPair("e", "edit"),
			hintPair("␣", "done"),
			hintPair("p", "prio"),
			hintPair("y", "copy"),
			hintPair("i", "id"),
		}
		if p := m.selectedPrompt(); p != nil && strings.TrimSpace(p.Issue) != "" {
			hints = append(hints, hintPair("o", "issue"))
		}
		hints = append(hints, hintPair("x", "send"), hintPair("esc", "back"))
	case m.focusPreview && m.IsSplitPane():
		hints = []string{
			hintPair("j/k", "scroll"),
			hintPair("g/G", "top/end"),
			hintPair("enter", "expand"),
			hintPair("tab", "list"),
			hintPair("e", "edit"),
			hintPair("␣", "done"),
			hintPair("y", "copy"),
			hintPair("i", "id"),
		}
		if p := m.selectedPrompt(); p != nil && strings.TrimSpace(p.Issue) != "" {
			hints = append(hints, hintPair("o", "issue"))
		}
		hints = append(hints, hintPair("x", "send"))
	default:
		hints = []string{
			hintPair("enter", "open"),
			hintPair("n", "new"),
			hintPair("e", "edit"),
			hintPair("␣", "done"),
			hintPair("p", "prio"),
			hintPair("y", "copy"),
			hintPair("i", "id"),
			hintPair("x", "send"),
		}
		if m.IsSplitPane() {
			hints = append(hints, hintPair("tab", "pane"))
		}
		hints = append(hints, hintPair("f", "filter"), hintPair("/", "search"), hintPair("?", "help"), hintPair("a", "about"))
	}

	left := ""
	if m.statusMsg != "" {
		toast := styleFooter.Render(m.statusMsg)
		switch {
		case strings.HasPrefix(m.statusMsg, "✓"):
			toast = styleSuccess.Render(m.statusMsg)
		case strings.Contains(strings.ToLower(m.statusMsg), "failed") || strings.Contains(strings.ToLower(m.statusMsg), "error"):
			toast = styleDanger.Render(m.statusMsg)
		}
		left = toast + styleMuted.Render(" │ ") + strings.Join(hints, "  ")
	} else {
		left = strings.Join(hints, "  ")
	}

	legend := priorityLegend(m.width)
	if legend == "" {
		return " " + ansi.Truncate(left, max(1, m.width-2), "…")
	}
	legendW := lipgloss.Width(legend)
	maxLeft := max(1, m.width-2-legendW-2)
	leftW := lipgloss.Width(left)
	if leftW > maxLeft {
		left = ansi.Truncate(left, maxLeft, "…")
		leftW = lipgloss.Width(left)
	}
	pad := max(2, m.width-2-leftW-legendW)
	return " " + left + strings.Repeat(" ", pad) + legend
}

func matchesSearch(p model.Prompt, lowerQuery string) bool {
	return strings.Contains(strings.ToLower(p.Title), lowerQuery) ||
		strings.Contains(strings.ToLower(p.Agent), lowerQuery) ||
		strings.Contains(strings.ToLower(p.ID), lowerQuery) ||
		strings.Contains(strings.ToLower(p.Body), lowerQuery)
}

func cycleNext[T comparable](items []T, cur T) T { return cycleStep(items, cur, 1) }

func cycleStep[T comparable](items []T, cur T, delta int) T {
	return items[(slices.Index(items, cur)+delta+len(items))%len(items)]
}

func focusMark(active bool) string {
	if active {
		return styleAccent.Render("●")
	}
	return " "
}
