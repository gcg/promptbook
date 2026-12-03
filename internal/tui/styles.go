package tui

import (
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	glamouransi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/lipgloss"
	"github.com/gcg/promptbook/internal/model"
)

const (
	splitPaneBreakpoint = 110
	minTermWidth        = 40
	minTermHeight       = 10
)

var (
	// Terminal-native ANSI 0-15 palette so Promptbook inherits the user's
	// terminal/tmux colorscheme automatically on both dark and light themes.
	styleAccent        = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true)
	styleCyan          = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styleSuccess       = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleWarn          = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleDanger        = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	styleMuted         = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleSection       = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Bold(true)
	styleBorder        = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleBorderFocused = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))

	styleRow         = lipgloss.NewStyle()
	styleRowSelected = lipgloss.NewStyle().Bold(true)
	styleRowDone     = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Faint(true)
	styleFooter      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleFooterKey   = lipgloss.NewStyle().Bold(true)

	stylePriorityHigh   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	stylePriorityNormal = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	stylePriorityLow    = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))

	styleMDSyntax     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleMDHeading    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("4"))
	styleMDBold       = lipgloss.NewStyle().Bold(true)
	styleMDItalic     = lipgloss.NewStyle().Italic(true)
	styleMDBoldItalic = lipgloss.NewStyle().Bold(true).Italic(true)
	styleMDCode       = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleMDQuote      = lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("8"))
	styleMDBullet     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	styleMDLink       = lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Color("6"))
)

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }
func uintPtr(u uint) *uint    { return &u }

// defaultMarkdownStyle is a terminal-native ANSI 0-15 Glamour style built once
// so rendered Markdown inherits the terminal's default foreground/background on
// both dark and light themes (including inside tmux where OSC 11 queries fail).
var defaultMarkdownStyle = glamouransi.StyleConfig{
	Document: glamouransi.StyleBlock{
		Margin: uintPtr(0),
	},
	BlockQuote: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			Color:  strPtr("8"),
			Italic: boolPtr(true),
		},
		Indent:      uintPtr(1),
		IndentToken: strPtr("│ "),
	},
	Paragraph: glamouransi.StyleBlock{},
	List: glamouransi.StyleList{
		LevelIndent: 2,
	},
	Heading: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			BlockSuffix: "\n",
			Color:       strPtr("4"),
			Bold:        boolPtr(true),
		},
	},
	H1: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			Prefix: "# ",
		},
	},
	H2: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			Prefix: "## ",
		},
	},
	H3: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			Prefix: "### ",
		},
	},
	H4: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			Prefix: "#### ",
		},
	},
	H5: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			Prefix: "##### ",
		},
	},
	H6: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			Prefix: "###### ",
			Color:  strPtr("6"),
			Bold:   boolPtr(false),
		},
	},
	Strikethrough: glamouransi.StylePrimitive{
		CrossedOut: boolPtr(true),
	},
	Emph: glamouransi.StylePrimitive{
		Italic: boolPtr(true),
	},
	Strong: glamouransi.StylePrimitive{
		Bold: boolPtr(true),
	},
	HorizontalRule: glamouransi.StylePrimitive{
		Color:  strPtr("8"),
		Format: "\n────────\n",
	},
	Item: glamouransi.StylePrimitive{
		BlockPrefix: "• ",
	},
	Enumeration: glamouransi.StylePrimitive{
		BlockPrefix: ". ",
	},
	Task: glamouransi.StyleTask{
		Ticked:   "[✓] ",
		Unticked: "[ ] ",
	},
	Link: glamouransi.StylePrimitive{
		Color:     strPtr("6"),
		Underline: boolPtr(true),
	},
	LinkText: glamouransi.StylePrimitive{
		Color: strPtr("6"),
		Bold:  boolPtr(true),
	},
	Image: glamouransi.StylePrimitive{
		Color:     strPtr("5"),
		Underline: boolPtr(true),
	},
	ImageText: glamouransi.StylePrimitive{
		Color:  strPtr("8"),
		Format: "Image: {{.text}} →",
	},
	Code: glamouransi.StyleBlock{
		StylePrimitive: glamouransi.StylePrimitive{
			Prefix: "`",
			Suffix: "`",
			Color:  strPtr("3"),
		},
	},
	CodeBlock: glamouransi.StyleCodeBlock{
		StyleBlock: glamouransi.StyleBlock{
			Margin: uintPtr(2),
		},
		// Exact hex keys from chroma's terminal16 table so syntax highlighting
		// emits pure ANSI 0-15 SGR codes and leaves normal text uncolored.
		Chroma: &glamouransi.Chroma{
			Error:               glamouransi.StylePrimitive{Color: strPtr("#7f0000")},
			Comment:             glamouransi.StylePrimitive{Color: strPtr("#555555")},
			CommentPreproc:      glamouransi.StylePrimitive{Color: strPtr("#555555")},
			Keyword:             glamouransi.StylePrimitive{Color: strPtr("#7f007f")},
			KeywordReserved:     glamouransi.StylePrimitive{Color: strPtr("#7f007f")},
			KeywordNamespace:    glamouransi.StylePrimitive{Color: strPtr("#7f007f")},
			KeywordType:         glamouransi.StylePrimitive{Color: strPtr("#007f7f")},
			Operator:            glamouransi.StylePrimitive{Color: strPtr("#7f0000")},
			NameBuiltin:         glamouransi.StylePrimitive{Color: strPtr("#00007f")},
			NameTag:             glamouransi.StylePrimitive{Color: strPtr("#007f7f")},
			NameAttribute:       glamouransi.StylePrimitive{Color: strPtr("#7f7fe0")},
			NameClass:           glamouransi.StylePrimitive{Color: strPtr("#007f7f"), Bold: boolPtr(true)},
			NameConstant:        glamouransi.StylePrimitive{Color: strPtr("#007f7f")},
			NameDecorator:       glamouransi.StylePrimitive{Color: strPtr("#7f7fe0")},
			NameFunction:        glamouransi.StylePrimitive{Color: strPtr("#00007f")},
			LiteralNumber:       glamouransi.StylePrimitive{Color: strPtr("#7f007f")},
			LiteralString:       glamouransi.StylePrimitive{Color: strPtr("#007f00")},
			LiteralStringEscape: glamouransi.StylePrimitive{Color: strPtr("#007f00")},
			GenericDeleted:      glamouransi.StylePrimitive{Color: strPtr("#7f0000")},
			GenericEmph:         glamouransi.StylePrimitive{Italic: boolPtr(true)},
			GenericInserted:     glamouransi.StylePrimitive{Color: strPtr("#007f00")},
			GenericStrong:       glamouransi.StylePrimitive{Bold: boolPtr(true)},
			GenericSubheading:   glamouransi.StylePrimitive{Color: strPtr("#555555")},
		},
	},
	DefinitionDescription: glamouransi.StylePrimitive{
		BlockPrefix: "\n🠶 ",
	},
}

func markdownStyleConfig() glamouransi.StyleConfig { return defaultMarkdownStyle }

// applyNativeTextInputStyles replaces bubbles' hardcoded 256-color defaults
// with terminal-native ANSI 0-15 styles so inputs adapt cleanly to light and dark themes.
func applyNativeTextInputStyles(ti *textinput.Model) {
	ti.PlaceholderStyle = styleMuted
	ti.CompletionStyle = styleMuted
}

// applyNativeTextareaStyles removes bubbles' hardcoded cursor-line background
// (which renders black on light terminals when OSC 11 detection defaults to dark)
// and replaces 256-color defaults with terminal-native ANSI 0-15 styles.
func applyNativeTextareaStyles(ta *textarea.Model) {
	ta.FocusedStyle = textarea.Style{
		Base:             lipgloss.NewStyle(),
		CursorLine:       lipgloss.NewStyle(),
		CursorLineNumber: styleMuted,
		EndOfBuffer:      lipgloss.NewStyle(),
		LineNumber:       styleMuted,
		Placeholder:      styleMuted,
		Prompt:           styleBorderFocused,
		Text:             lipgloss.NewStyle(),
	}
	ta.BlurredStyle = textarea.Style{
		Base:             lipgloss.NewStyle(),
		CursorLine:       lipgloss.NewStyle(),
		CursorLineNumber: styleMuted,
		EndOfBuffer:      lipgloss.NewStyle(),
		LineNumber:       styleMuted,
		Placeholder:      styleMuted,
		Prompt:           styleMuted,
		Text:             lipgloss.NewStyle(),
	}
}

func priorityDot(p model.Priority) string {
	switch p {
	case model.PriorityHigh:
		return stylePriorityHigh.Render("●")
	case model.PriorityLow:
		return stylePriorityLow.Render("●")
	default:
		return stylePriorityNormal.Render("●")
	}
}

func priorityLabel(p model.Priority) string {
	name := string(p)
	if name == "" {
		name = string(model.PriorityNormal)
	}
	return priorityDot(p) + " " + styleMuted.Render(name)
}

func priorityLegend(width int) string {
	switch {
	case width >= 90:
		return fmt.Sprintf("%s %s  %s %s  %s %s",
			priorityDot(model.PriorityHigh), styleMuted.Render("high"),
			priorityDot(model.PriorityNormal), styleMuted.Render("normal"),
			priorityDot(model.PriorityLow), styleMuted.Render("low"))
	case width >= 60:
		return fmt.Sprintf("%s %s %s %s %s %s",
			priorityDot(model.PriorityHigh), styleMuted.Render("hi"),
			priorityDot(model.PriorityNormal), styleMuted.Render("mid"),
			priorityDot(model.PriorityLow), styleMuted.Render("lo"))
	default:
		return ""
	}
}

func dueBadge(due *time.Time, status model.Status, now time.Time) string {
	if due == nil || status == model.StatusDone {
		return ""
	}
	if due.Before(now) {
		return styleDanger.Render("OVERDUE")
	}
	dl, nl := due.Local(), now.Local()
	dy, dm, dd := dl.Date()
	ny, nm, nd := nl.Date()
	ty, tm, td := nl.AddDate(0, 0, 1).Date()
	switch {
	case dy == ny && dm == nm && dd == nd:
		return styleWarn.Render("today " + dl.Format("15:04"))
	case dy == ty && dm == tm && dd == td:
		return styleMuted.Render("tmrw " + dl.Format("15:04"))
	default:
		return styleMuted.Render(dl.Format("01-02 15:04"))
	}
}
