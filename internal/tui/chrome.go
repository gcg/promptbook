package tui

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/atotto/clipboard"
	osc52 "github.com/aymanbagabas/go-osc52/v2"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/gcg/promptbook/internal/model"
)

// renderTitledPane renders a rounded box of exact display dimensions (width x height)
// with leftTitle and optional rightMeta embedded in the top border. Every line is
// guaranteed to have lipgloss.Width(line) == width.
func renderTitledPane(leftTitle, rightMeta, body string, width, height int, focused bool) string {
	width = max(6, width)
	height = max(3, height)
	bs := styleBorder
	if focused {
		bs = styleBorderFocused
	}

	top := renderTopBorder(leftTitle, rightMeta, width, bs)
	innerW := max(1, width-4) // "│ " + content + " │"
	innerH := max(1, height-2)

	rawLines := strings.Split(body, "\n")
	lines := make([]string, 0, height)
	lines = append(lines, top)
	leftWall, rightWall := bs.Render("│")+" ", " "+bs.Render("│")
	for i := range innerH {
		line := ""
		if i < len(rawLines) {
			line = rawLines[i]
		}
		w := lipgloss.Width(line)
		if w > innerW {
			line = ansi.Truncate(line, innerW, "")
			w = lipgloss.Width(line)
		}
		if pad := innerW - w; pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		lines = append(lines, leftWall+line+rightWall)
	}
	lines = append(lines, bs.Render("╰"+strings.Repeat("─", width-2)+"╯"))
	return strings.Join(lines, "\n")
}

func topBorderLayout(leftTitle, rightMeta string, width int) (left, right string, fill int, ok bool) {
	// Outer caps: "╭─" (2) and "─╮" (2) => budget = width - 4.
	budget := max(2, width-4)
	if budget < 4 {
		return "", "", 0, false
	}
	left = strings.TrimSpace(leftTitle)
	right = strings.TrimSpace(rightMeta)

	leftW, rightW := 0, 0
	if left != "" {
		leftW = lipgloss.Width(left) + 2 // " " + left + " "
	}
	if right != "" {
		rightW = lipgloss.Width(right) + 2 // " " + right + " "
	}

	if right != "" && leftW+rightW+1 > budget {
		// Try shrinking leftTitle first while preserving rightMeta.
		maxLeft := budget - rightW - 3 // 2 spaces around left + at least 1 dash
		if maxLeft >= 4 {
			left = ansi.Truncate(left, maxLeft, "…")
			leftW = lipgloss.Width(left) + 2
		} else {
			right, rightW = "", 0
		}
	}
	if left != "" && leftW > budget {
		left = ansi.Truncate(left, max(1, budget-2), "…")
		leftW = lipgloss.Width(left) + 2
	}
	return left, right, max(0, budget-leftW-rightW), true
}

func renderTopBorder(leftTitle, rightMeta string, width int, bs lipgloss.Style) string {
	left, right, fill, ok := topBorderLayout(leftTitle, rightMeta, width)
	if !ok {
		return bs.Render("╭" + strings.Repeat("─", width-2) + "╮")
	}

	var b strings.Builder
	b.WriteString(bs.Render("╭─"))
	if left != "" {
		b.WriteString(" " + left + " ")
	}
	if fill > 0 {
		b.WriteString(bs.Render(strings.Repeat("─", fill)))
	}
	if right != "" {
		b.WriteString(" " + right + " ")
	}
	b.WriteString(bs.Render("─╮"))
	return b.String()
}

// topBorderRightMetaBounds returns the inclusive X column range [startX, endX]
// occupied by rightMeta (including its 1-column surrounding spaces) inside a
// pane of the given width.
func topBorderRightMetaBounds(leftTitle, rightMeta string, width int) (startX, endX int, ok bool) {
	width = max(6, width)
	_, right, _, layoutOK := topBorderLayout(leftTitle, rightMeta, width)
	if !layoutOK || right == "" {
		return 0, 0, false
	}
	rightW := lipgloss.Width(right) + 2 // " " + right + " "
	endX = width - 3                    // just before "─╮" (cols width-2, width-1)
	startX = endX - rightW + 1
	return startX, endX, true
}

func renderProgressBar(done, total int) string {
	if total <= 0 {
		return styleMuted.Render("0/0")
	}
	const cells = 4
	filled := (done*cells + total/2) / total
	if done > 0 && filled == 0 {
		filled = 1
	}
	if done < total && filled == cells {
		filled = cells - 1
	}
	filled = max(0, min(cells, filled))
	return styleSuccess.Render(strings.Repeat("█", filled)) +
		styleMuted.Render(strings.Repeat("░", cells-filled)) + " " +
		styleMuted.Render(fmt.Sprintf("%d/%d", done, total))
}

func formatPromptClipboard(p model.Prompt) string {
	if body := strings.TrimSpace(p.Body); body != "" {
		return body
	}
	return p.Title
}

func defaultCopyClipboard(w io.Writer, text string) tea.Cmd {
	return func() tea.Msg {
		if w == os.Stdout {
			_ = clipboard.WriteAll(text)
		}
		seq := osc52.New(text)
		if os.Getenv("TMUX") != "" {
			seq = seq.Tmux()
		}
		_, _ = seq.WriteTo(w)
		return nil
	}
}
