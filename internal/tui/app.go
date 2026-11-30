package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promtbook/internal/model"
	"github.com/gcg/promtbook/internal/store"
)

type FilterMode string
type viewMode int

const (
	FilterAll      FilterMode = "all"
	FilterOpen     FilterMode = "open"
	FilterAgent    FilterMode = "agent"
	FilterPriority FilterMode = "priority"

	modeList viewMode = iota
	modeViewer
	modeSearch
	modeConfirmDelete
	modeHelp
	modeEditor
	modeOnboarding
	modeSettings
)

var (
	filterCycle = []FilterMode{FilterAll, FilterOpen, FilterAgent, FilterPriority}
	sortCycle   = []model.SortMode{model.SortDefault, model.SortPriority, model.SortCreated, model.SortUpdated}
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
	filter                 FilterMode
	sort                   model.SortMode
	searchQuery, statusMsg string
	all, visible           []model.Prompt
	cursor, width, height  int
	splitBP                int
	focusPreview           bool
	watchEnabled           bool
	watchCh                <-chan PromptsChangedMsg
	stopWatch              func() error
}

func Run(loc store.Location) error {
	// Detect terminal light/dark background before Bubble Tea starts reading stdin.
	_ = lipgloss.HasDarkBackground()
	var st *store.Store
	if loc.Exists {
		st = store.Open(loc.StoreDir)
	}
	m := NewModel(st, loc)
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
	finalModel, err = tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

func NewModel(st *store.Store, loc store.Location) Model {
	ti := textinput.New()
	ti.Placeholder, ti.CharLimit = "search prompts...", 128
	m := Model{store: st, loc: loc, viewer: promptViewer{vp: viewport.New(60, 20), width: 60}, searchInput: ti, filter: FilterAll, sort: model.SortDefault, width: 80, height: 24, splitBP: splitPaneBreakpoint}
	if !loc.Exists {
		m.mode, m.onboarding = modeOnboarding, NewOnboardingModel(loc)
		m.onboarding.SetWidth(m.width)
		return m
	}
	if st != nil {
		if cfg, err := st.LoadConfig(); err == nil {
			m.splitBP, m.sort = cfg.SplitBreakpoint, cfg.DefaultSort
		}
	}
	m.reload()
	return m
}

func (m Model) Init() tea.Cmd                  { return waitForWatch(m.watchCh) }
func (m Model) IsSplitPane() bool              { return m.width >= m.splitBP }
func (m Model) InViewer() bool                 { return m.mode == modeViewer }
func (m Model) InEditor() bool                 { return m.mode == modeEditor }
func (m Model) InOnboarding() bool             { return m.mode == modeOnboarding }
func (m Model) InSettings() bool               { return m.mode == modeSettings }
func (m Model) SortMode() model.SortMode       { return m.sort }
func (m Model) FilterMode() FilterMode         { return m.filter }
func (m Model) ViewerWidth() int               { return m.viewer.width }
func (m Model) VisiblePrompts() []model.Prompt { return append([]model.Prompt(nil), m.visible...) }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case PromptsChangedMsg:
		if m.store != nil && m.mode != modeOnboarding {
			m.reload()
			if m.mode == modeEditor {
				m.editor.checkExternalChange(m.all)
			}
		}
		return m, waitForWatch(m.watchCh)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.IsSplitPane() && m.mode == modeViewer {
			m.mode, m.focusPreview = modeList, true
		}
		if m.mode == modeEditor {
			m.editor.SetSize(m.width, m.height)
		}
		m.onboarding.SetWidth(m.width)
		m.settings.SetWidth(m.width)
		m.resizeViewer()
		m.syncViewer()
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
				m.mode, m.statusMsg = modeList, "initialized "+storeDir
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
				m.mode, m.statusMsg = modeList, "saved "+saved.ID
				m.reload()
				return m, nil
			}
			if done {
				m.mode = modeList
			}
			return m, cmd
		case modeSettings:
			if saved, cancelled := m.settings.Update(msg); saved {
				m.splitBP, m.sort, m.mode, m.statusMsg = m.settings.cfg.SplitBreakpoint, m.settings.cfg.DefaultSort, modeList, "settings saved"
				m.resizeViewer()
				m.rebuildVisible()
			} else if cancelled {
				m.mode = modeList
			}
			return m, nil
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
						m.statusMsg = "deleted " + p.ID
						m.reload()
					}
				}
			}
			if strings.EqualFold(k, "y") || strings.EqualFold(k, "n") || k == "esc" {
				m.mode = modeList
			}
		case modeHelp:
			if k == "?" || k == "esc" || k == "q" || k == "enter" {
				m.mode = modeList
			}
		case modeViewer:
			if k == "esc" || k == "q" {
				m.mode = modeList
			} else if k == " " {
				m.toggleDone()
			} else {
				var cmd tea.Cmd
				m.viewer.vp, cmd = m.viewer.vp.Update(msg)
				return m, cmd
			}
		default:
			return m.updateList(msg)
		}
	}
	return m, nil
}

func (m Model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.statusMsg = ""
	k := msg.String()
	if m.focusPreview && m.IsSplitPane() {
		if k == "esc" || k == "q" {
			if k == "q" {
				return m, tea.Quit
			}
			m.focusPreview = false
			return m, nil
		}
		var cmd tea.Cmd
		m.viewer.vp, cmd = m.viewer.vp.Update(msg)
		return m, cmd
	}
	switch k {
	case "q":
		return m, tea.Quit
	case "j", "down", "k", "up":
		if k == "j" || k == "down" {
			m.cursor = min(m.cursor+1, max(0, len(m.visible)-1))
		} else {
			m.cursor = max(0, m.cursor-1)
		}
		m.syncViewer()
	case "enter":
		if m.selectedPrompt() != nil && m.IsSplitPane() {
			m.focusPreview = true
		} else if m.selectedPrompt() != nil {
			m.mode = modeViewer
			m.resizeViewer()
			m.syncViewer()
		}
	case "esc":
		if m.searchQuery != "" {
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.rebuildVisible()
		}
	case " ":
		m.toggleDone()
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
		m.settings.SetWidth(m.width)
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
	case "?":
		m.mode = modeHelp
	}
	return m, nil
}

func (m *Model) startWatching() {
	if m.store == nil || m.watchCh != nil {
		return
	}
	ch, stop, err := StartWatcher(m.store.PromptsDir(), defaultWatchDebounce)
	if err != nil {
		return
	}
	m.watchCh, m.stopWatch = ch, stop
}

func (m *Model) reload() {
	if m.store != nil {
		var warns []error
		if m.all, warns = m.store.List(); len(warns) > 0 {
			m.statusMsg = fmt.Sprintf("%d prompt file warning(s)", len(warns))
		}
	}
	m.rebuildVisible()
}

func (m *Model) rebuildVisible() {
	selectedID := ""
	if p := m.selectedPrompt(); p != nil {
		selectedID = p.ID
	}
	q, filtered := strings.ToLower(m.searchQuery), make([]model.Prompt, 0, len(m.all))
	for _, p := range m.all {
		if (m.filter == FilterAll || (m.filter == FilterOpen && p.Status == model.StatusOpen) ||
			(m.filter == FilterAgent && strings.TrimSpace(p.Agent) != "") ||
			(m.filter == FilterPriority && p.Priority == model.PriorityHigh)) &&
			(q == "" || strings.Contains(strings.ToLower(p.Title+" "+p.Body+" "+p.Agent+" "+p.ID), q)) {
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
	updated, nextStatus, action := *p, model.StatusDone, "completed"
	if updated.Status == model.StatusDone {
		nextStatus, action = model.StatusOpen, "reopened"
	}
	updated.Status = nextStatus
	updated.AppendHistory("user", action, "", time.Now().UTC())
	if err := m.store.Save(&updated); err != nil {
		m.statusMsg = "save failed: " + err.Error()
		return
	}
	m.reload()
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
		m.viewer.setPrompt(m.selectedPrompt())
	}
}

func (m *Model) resizeViewer() {
	bodyH := max(4, m.height-2)
	if m.IsSplitPane() {
		rsW := max(20, m.width-max(36, m.width*42/100)-4)
		m.viewer.setSize(max(18, rsW-2), max(4, bodyH-2))
		return
	}
	m.viewer.setSize(m.width-2, bodyH)
}

func (m Model) View() string {
	bodyH, body := max(4, m.height-2), ""
	switch m.mode {
	case modeOnboarding:
		body = m.onboarding.View()
	case modeEditor:
		body = m.editor.View()
	case modeSettings:
		body = m.settings.View()
	case modeHelp:
		body = stylePaneFocused.Width(max(20, m.width-2)).Render(styleAccent.Render("Keybindings") + "\n  j/k, ↑/↓ navigate/scroll • enter view/focus • esc back/clear\n  n new • e edit • space done • d del • f filter • / search • s sort • , settings • ? help • q quit")
	case modeViewer:
		body = m.viewer.vp.View()
	default:
		if m.IsSplitPane() {
			leftW, paneH, ls, rs := max(36, m.width*42/100), max(4, bodyH-2), stylePaneFocused, stylePane
			if m.focusPreview {
				ls, rs = stylePane, stylePaneFocused
			}
			body = lipgloss.JoinHorizontal(lipgloss.Top,
				ls.Width(leftW).Height(paneH).Render(m.renderList(leftW-2, paneH)),
				rs.Width(max(20, m.width-leftW-4)).Height(paneH).Render(m.viewer.vp.View()))
		} else {
			body = m.renderList(m.width, bodyH)
		}
	}
	title := fmt.Sprintf("promptbook • %s  [filter:%s  sort:%s]", filepath.Base(m.loc.WorkspaceDir), m.filter, m.sort)
	if m.searchQuery != "" {
		title += fmt.Sprintf("  [/%s]", m.searchQuery)
	}
	return styleHeader.Width(max(20, m.width)).Render(title) + "\n" + body + "\n" + m.renderFooter()
}

func (m Model) renderList(width, height int) string {
	if len(m.visible) == 0 {
		return styleMuted.Render("  No prompts match the current filter.")
	}
	lines, cursorLine, now := make([]string, 0, len(m.visible)+2), 0, time.Now()
	var lastSection model.Status
	for i, p := range m.visible {
		if i == 0 || p.Status != lastSection {
			label := "OPEN"
			if p.Status == model.StatusDone {
				label = "COMPLETED"
			}
			lines, lastSection = append(lines, styleSection.Render(label)), p.Status
		}
		if i == m.cursor {
			cursorLine = len(lines)
		}
		check, agent, due, badge, title, st := "[ ]", "", "", priorityBadge(p.Priority), p.Title, styleRow
		if p.Status == model.StatusDone {
			check, st = "[x]", styleRowDone
		}
		if i == m.cursor {
			st = styleRowSelected
		}
		if p.Agent != "" {
			agent = " @" + p.Agent
		}
		if db := dueBadge(p.Due, p.Status, now); db != "" {
			due = " " + db
		}
		if avail := width - (lipgloss.Width(check) + 1 + lipgloss.Width(badge) + 1 + lipgloss.Width(agent) + lipgloss.Width(due) + 2); width > 0 && avail > 3 && len([]rune(title)) > avail {
			title = string([]rune(title)[:avail-3]) + "..."
		}
		lines = append(lines, st.Render(fmt.Sprintf("%s %s %s%s%s", check, badge, title, agent, due)))
	}
	if height > 0 && len(lines) > height {
		start := min(max(0, cursorLine-height/2), len(lines)-height)
		lines = lines[start : start+height]
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderFooter() string {
	switch m.mode {
	case modeSearch:
		return styleFooter.Render("/ " + m.searchInput.View() + "  (enter apply • esc clear)")
	case modeConfirmDelete:
		if p := m.selectedPrompt(); p != nil {
			return styleDanger.Render(fmt.Sprintf("Delete %q? [y/N]", p.Title))
		}
	case modeViewer:
		return styleFooter.Render("j/k scroll • space toggle done • esc back • ctrl+c quit")
	case modeOnboarding:
		return styleFooter.Render("j/k select • space toggle • enter initialize • q quit")
	case modeEditor:
		return styleFooter.Render("enter/tab next field • ctrl+p preview • ctrl+s save • esc cancel")
	case modeSettings:
		return styleFooter.Render("j/k move • space/←/→ adjust • enter save • esc back")
	case modeHelp:
		return styleFooter.Render("press ? or esc to close help")
	}
	const hint = "n new • e edit • space done • d del • f filter • / search • s sort • , settings • ? help • q quit"
	if m.statusMsg != "" {
		return styleFooter.Render(m.statusMsg + "  |  " + hint)
	}
	return styleFooter.Render(hint)
}

func cycleNext[T comparable](items []T, cur T) T { return cycleStep(items, cur, 1) }

func cycleStep[T comparable](items []T, cur T, delta int) T {
	return items[(slices.Index(items, cur)+delta+len(items))%len(items)]
}

func focusMark(active bool) string {
	if active {
		return styleAccent.Render("▸")
	}
	return " "
}
