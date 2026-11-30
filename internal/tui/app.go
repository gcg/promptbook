package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promtbook/internal/model"
	"github.com/gcg/promtbook/internal/store"
)

type FilterMode string

const (
	FilterAll      FilterMode = "all"
	FilterOpen     FilterMode = "open"
	FilterAgent    FilterMode = "agent"
	FilterPriority FilterMode = "priority"
)

type viewMode int

const (
	modeList viewMode = iota
	modeViewer
	modeSearch
	modeConfirmDelete
	modeHelp
)

var (
	filterCycle = []FilterMode{FilterAll, FilterOpen, FilterAgent, FilterPriority}
	sortCycle   = []model.SortMode{model.SortDefault, model.SortPriority, model.SortCreated, model.SortUpdated}
)

type Model struct {
	store                 *store.Store
	loc                   store.Location
	styles                styles
	viewer                promptViewer
	searchInput           textinput.Model
	mode                  viewMode
	filter                FilterMode
	sort                  model.SortMode
	searchQuery           string
	all, visible          []model.Prompt
	cursor, width, height int
	focusPreview          bool
	statusMsg             string
}

func Run(loc store.Location) error {
	_, err := tea.NewProgram(NewModel(store.Open(loc.StoreDir), loc), tea.WithAltScreen()).Run()
	return err
}

func NewModel(st *store.Store, loc store.Location) Model {
	ti := textinput.New()
	ti.Placeholder, ti.CharLimit = "search prompts...", 128
	s := defaultStyles()
	m := Model{
		store: st, loc: loc, styles: s, viewer: newPromptViewer(s),
		searchInput: ti, filter: FilterAll, sort: model.SortDefault, width: 80, height: 24,
	}
	m.reload()
	return m
}

func (m Model) Init() tea.Cmd                  { return nil }
func (m Model) IsSplitPane() bool              { return m.width >= splitPaneBreakpoint }
func (m Model) InViewer() bool                 { return m.mode == modeViewer }
func (m Model) SortMode() model.SortMode       { return m.sort }
func (m Model) FilterMode() FilterMode         { return m.filter }
func (m Model) VisiblePrompts() []model.Prompt { return append([]model.Prompt(nil), m.visible...) }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.IsSplitPane() && m.mode == modeViewer {
			m.mode, m.focusPreview = modeList, true
		}
		m.resizeViewer()
		m.viewer.setPrompt(m.selectedPrompt())
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeSearch:
			if k := msg.String(); k == "enter" || k == "esc" {
				if k == "esc" {
					m.searchInput.SetValue("")
				}
				m.searchQuery = strings.TrimSpace(m.searchInput.Value())
				m.searchInput.Blur()
				m.mode = modeList
				m.rebuildVisible()
				return m, nil
			}
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			m.searchQuery = strings.TrimSpace(m.searchInput.Value())
			m.rebuildVisible()
			return m, cmd
		case modeConfirmDelete:
			switch strings.ToLower(msg.String()) {
			case "y":
				if p := m.selectedPrompt(); p != nil {
					if err := m.store.Delete(p.ID); err != nil {
						m.statusMsg = "delete failed: " + err.Error()
					} else {
						m.statusMsg = "deleted " + p.ID
						m.reload()
					}
				}
				m.mode = modeList
			case "n", "esc":
				m.mode = modeList
			}
		case modeHelp:
			if k := msg.String(); k == "?" || k == "esc" || k == "q" || k == "enter" {
				m.mode = modeList
			}
		case modeViewer:
			if k := msg.String(); k == "esc" || k == "q" {
				m.mode = modeList
			} else if k == " " {
				m.toggleDone()
			} else {
				return m, m.viewer.update(msg)
			}
		default:
			return m.updateList(msg)
		}
	}
	return m, nil
}

func (m Model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.statusMsg = ""
	if m.focusPreview && m.IsSplitPane() {
		switch msg.String() {
		case "esc":
			m.focusPreview = false
			return m, nil
		case "q":
			return m, tea.Quit
		default:
			return m, m.viewer.update(msg)
		}
	}
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "j", "down":
		if m.cursor < len(m.visible)-1 {
			m.cursor++
			m.viewer.setPrompt(m.selectedPrompt())
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
			m.viewer.setPrompt(m.selectedPrompt())
		}
	case "enter":
		if m.selectedPrompt() != nil {
			if m.IsSplitPane() {
				m.focusPreview = true
			} else {
				m.mode = modeViewer
				m.resizeViewer()
				m.viewer.setPrompt(m.selectedPrompt())
			}
		}
	case "esc":
		if m.searchQuery != "" {
			m.searchQuery = ""
			m.searchInput.SetValue("")
			m.rebuildVisible()
		}
	case " ":
		m.toggleDone()
	case "d":
		if m.selectedPrompt() != nil {
			m.mode = modeConfirmDelete
		}
	case "f":
		m.filter = cycleNext(filterCycle, m.filter)
		m.rebuildVisible()
	case "s":
		m.sort = cycleNext(sortCycle, m.sort)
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

func (m *Model) reload() {
	if m.store == nil {
		m.all = nil
		m.rebuildVisible()
		return
	}
	var warns []error
	m.all, warns = m.store.List()
	if len(warns) > 0 {
		m.statusMsg = fmt.Sprintf("%d prompt file warning(s)", len(warns))
	}
	m.rebuildVisible()
}

func (m *Model) rebuildVisible() {
	var selectedID string
	if p := m.selectedPrompt(); p != nil {
		selectedID = p.ID
	}
	q := strings.ToLower(m.searchQuery)
	filtered := make([]model.Prompt, 0, len(m.all))
	for _, p := range m.all {
		if matchesFilter(p, m.filter) && (q == "" || strings.Contains(strings.ToLower(p.Title+" "+p.Body+" "+p.Agent+" "+p.ID), q)) {
			filtered = append(filtered, p)
		}
	}
	model.SortPrompts(filtered, m.sort, time.Now())
	m.visible = filtered
	m.cursor = min(m.cursor, max(0, len(m.visible)-1))
	for i, p := range m.visible {
		if selectedID != "" && p.ID == selectedID {
			m.cursor = i
			break
		}
	}
	m.viewer.setPrompt(m.selectedPrompt())
}

func (m *Model) toggleDone() {
	p := m.selectedPrompt()
	if p == nil || m.store == nil {
		return
	}
	updated, now := *p, time.Now().UTC()
	if updated.Status == model.StatusDone {
		updated.Status = model.StatusOpen
		updated.AppendHistory("user", "reopened", "", now)
	} else {
		updated.Status = model.StatusDone
		updated.AppendHistory("user", "completed", "", now)
	}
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

func (m *Model) resizeViewer() {
	bodyH := max(6, m.height-4)
	if m.IsSplitPane() {
		m.viewer.setSize(m.width-max(36, m.width*42/100)-4, bodyH-2)
	} else {
		m.viewer.setSize(m.width-2, bodyH)
	}
}

func (m Model) View() string {
	var body string
	switch m.mode {
	case modeHelp:
		body = m.styles.paneFocused.Render(m.styles.accent.Render("Keybindings") + "\n" +
			"  j/k, ↑/↓  navigate/scroll  •  enter  view/focus  •  esc  back/clear\n" +
			"  space     toggle done      •  d      delete      •  f    filter\n" +
			"  /         search           •  s      sort        •  ?    help  •  q  quit")
	case modeViewer:
		body = m.viewer.view()
	default:
		if m.IsSplitPane() {
			bodyH, leftW := max(6, m.height-4), max(36, m.width*42/100)
			rightW := max(20, m.width-leftW-4)
			leftStyle, rightStyle := m.styles.paneFocused, m.styles.pane
			if m.focusPreview {
				leftStyle, rightStyle = m.styles.pane, m.styles.paneFocused
			}
			body = lipgloss.JoinHorizontal(lipgloss.Top,
				leftStyle.Width(leftW).Height(bodyH).Render(m.renderList(leftW-2)),
				rightStyle.Width(rightW).Height(bodyH).Render(m.viewer.view()),
			)
		} else {
			body = m.renderList(m.width)
		}
	}
	return m.renderHeader() + "\n" + body + "\n" + m.renderFooter()
}

func (m Model) renderHeader() string {
	ws := filepath.Base(m.loc.WorkspaceDir)
	if ws == "" || ws == "." {
		ws = "workspace"
	}
	title := fmt.Sprintf("promptbook • %s  [filter:%s  sort:%s]", ws, m.filter, m.sort)
	if m.searchQuery != "" {
		title += fmt.Sprintf("  [/%s]", m.searchQuery)
	}
	return m.styles.header.Width(max(20, m.width)).Render(title)
}

func (m Model) renderList(width int) string {
	if len(m.visible) == 0 {
		return "\n" + m.styles.muted.Render("  No prompts match the current filter.")
	}
	var b strings.Builder
	var lastSection model.Status
	for i, p := range m.visible {
		if i == 0 || p.Status != lastSection {
			label := "OPEN"
			if p.Status == model.StatusDone {
				label = "COMPLETED"
			}
			b.WriteString(m.styles.section.Render(label) + "\n")
			lastSection = p.Status
		}
		b.WriteString(m.renderRow(p, i == m.cursor, width) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m Model) renderRow(p model.Prompt, selected bool, width int) string {
	check, agent := "[ ]", ""
	if p.Status == model.StatusDone {
		check = "[x]"
	}
	if p.Agent != "" {
		agent = " @" + p.Agent
	}
	badge, title := m.styles.priorityBadge(p.Priority), p.Title
	if width > 0 {
		avail := width - (lipgloss.Width(check) + 1 + lipgloss.Width(badge) + 1 + lipgloss.Width(agent) + 2)
		if avail > 3 && len([]rune(title)) > avail {
			title = string([]rune(title)[:avail-3]) + "..."
		}
	}
	line := fmt.Sprintf("%s %s %s%s", check, badge, title, agent)
	if selected {
		return m.styles.rowSelected.Render(line)
	}
	if p.Status == model.StatusDone {
		return m.styles.rowDone.Render(line)
	}
	return m.styles.row.Render(line)
}

func (m Model) renderFooter() string {
	switch m.mode {
	case modeSearch:
		return m.styles.footer.Render("/ " + m.searchInput.View() + "  (enter apply • esc clear)")
	case modeConfirmDelete:
		title := ""
		if p := m.selectedPrompt(); p != nil {
			title = p.Title
		}
		return m.styles.danger.Render(fmt.Sprintf("Delete %q? [y/N]", title))
	case modeViewer:
		return m.styles.footer.Render("j/k scroll • space toggle done • esc back • ctrl+c quit")
	case modeHelp:
		return m.styles.footer.Render("press ? or esc to close help")
	default:
		hint := "j/k move • enter view • space done • d del • f filter • / search • s sort • ? help • q quit"
		if m.statusMsg != "" {
			hint = m.statusMsg + "  |  " + hint
		}
		return m.styles.footer.Render(hint)
	}
}

func matchesFilter(p model.Prompt, f FilterMode) bool {
	switch f {
	case FilterOpen:
		return p.Status == model.StatusOpen
	case FilterAgent:
		return strings.TrimSpace(p.Agent) != ""
	case FilterPriority:
		return p.Priority == model.PriorityHigh
	default:
		return true
	}
}

func cycleNext[T comparable](items []T, cur T) T {
	for i, v := range items {
		if v == cur {
			return items[(i+1)%len(items)]
		}
	}
	return items[0]
}
