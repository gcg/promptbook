package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

type mdKind uint8

const (
	mdPlain mdKind = iota
	mdSyntax
	mdHeading
	mdBold
	mdItalic
	mdBoldItalic
	mdCode
	mdQuote
	mdBullet
	mdLink
)

func highlightMarkdownTextarea(rendered, rawValue string) string {
	if strings.TrimSpace(rawValue) == "" {
		return rendered
	}
	lines := strings.Split(rendered, "\n")
	type parsedLine struct {
		prefix    string
		plain     []rune
		cursorIdx int
		cursorRaw string
	}
	parsed := make([]parsedLine, len(lines))
	for i, line := range lines {
		prefix, content := splitTextareaPrompt(line)
		plain, cursorIdx, cursorRaw := extractPlainAndCursor(content)
		parsed[i] = parsedLine{prefix: prefix, plain: plain, cursorIdx: cursorIdx, cursorRaw: cursorRaw}
	}
	inFence := initialFenceState(rawValue, func(i int) []rune { return parsed[i].plain }, len(parsed))
	for i, pl := range parsed {
		if len(pl.plain) == 0 {
			continue
		}
		kinds := classifyMarkdownLine(pl.plain, &inFence)
		lines[i] = pl.prefix + renderStyledRunes(pl.plain, kinds, pl.cursorIdx, pl.cursorRaw)
	}
	return strings.Join(lines, "\n")
}

// initialFenceState determines whether the first visible line in the textarea
// viewport starts inside a fenced code block by aligning visible lines against rawValue.
func initialFenceState(rawValue string, visibleLine func(int) []rune, visCount int) bool {
	if !strings.Contains(rawValue, "```") || visCount == 0 {
		return false
	}
	rawLines := strings.Split(rawValue, "\n")
	vis := make([]string, visCount)
	for i := range visCount {
		vis[i] = strings.TrimRight(string(visibleLine(i)), " ")
	}
	bestIdx, bestScore := 0, -1
	for start := range len(rawLines) {
		score, r := 0, start
		for v := 0; v < len(vis) && r < len(rawLines); v++ {
			rawTrim := strings.TrimRight(rawLines[r], " ")
			if vis[v] == rawTrim {
				score += 2
				r++
			} else if vis[v] != "" && strings.Contains(rawTrim, vis[v]) {
				score++
				if strings.HasSuffix(rawTrim, vis[v]) {
					r++
				}
			} else {
				break
			}
		}
		if score > bestScore {
			bestScore, bestIdx = score, start
		}
	}
	inFence := false
	for i := range bestIdx {
		if strings.HasPrefix(strings.TrimSpace(rawLines[i]), "```") {
			inFence = !inFence
		}
	}
	return inFence
}

func splitTextareaPrompt(line string) (string, string) {
	idx := strings.Index(line, "┃ ")
	if idx < 0 {
		return "", line
	}
	end := idx + len("┃ ")
	// Include any immediate ANSI reset following the styled prompt.
	for end < len(line) && line[end] == '\x1b' && end+1 < len(line) && line[end+1] == '[' {
		m := strings.IndexByte(line[end:], 'm')
		if m < 0 {
			break
		}
		seq := line[end : end+m+1]
		if isReverseANSI(seq) {
			break
		}
		end += m + 1
	}
	return line[:end], line[end:]
}

func extractPlainAndCursor(s string) ([]rune, int, string) {
	var runes []rune
	cursorIdx := -1
	cursorRaw := ""
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			m := strings.IndexByte(s[i:], 'm')
			if m >= 0 {
				seq := s[i : i+m+1]
				i += m + 1
				if isReverseANSI(seq) && cursorIdx == -1 && i < len(s) {
					r, sz := utf8.DecodeRuneInString(s[i:])
					rawEnd := i + sz
					if rawEnd < len(s) && s[rawEnd] == '\x1b' && rawEnd+1 < len(s) && s[rawEnd+1] == '[' {
						if rm := strings.IndexByte(s[rawEnd:], 'm'); rm >= 0 {
							rawEnd += rm + 1
						}
					}
					cursorIdx = len(runes)
					cursorRaw = seq + s[i:rawEnd]
					runes = append(runes, r)
					i = rawEnd
				}
				continue
			}
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		runes = append(runes, r)
		i += sz
	}
	return runes, cursorIdx, cursorRaw
}

func isReverseANSI(seq string) bool {
	if len(seq) < 4 || seq[0] != '\x1b' || seq[1] != '[' || seq[len(seq)-1] != 'm' {
		return false
	}
	for _, part := range strings.Split(seq[2:len(seq)-1], ";") {
		if part == "7" {
			return true
		}
	}
	return false
}

func classifyMarkdownLine(runes []rune, inFence *bool) []mdKind {
	n := len(runes)
	kinds := make([]mdKind, n)
	trimmed := strings.TrimSpace(string(runes))

	if strings.HasPrefix(trimmed, "```") {
		*inFence = !*inFence
		fillKind(kinds, 0, n, mdSyntax)
		return kinds
	}
	if *inFence {
		fillKind(kinds, 0, n, mdCode)
		return kinds
	}
	if isHorizontalRule(trimmed) {
		fillKind(kinds, 0, n, mdSyntax)
		return kinds
	}

	// Leading spaces.
	start := 0
	for start < n && runes[start] == ' ' {
		start++
	}
	if start >= n {
		return kinds
	}

	// Headings: # .. ###### followed by space.
	if runes[start] == '#' {
		h := start
		for h < n && h-start < 6 && runes[h] == '#' {
			h++
		}
		if h < n && runes[h] == ' ' {
			fillKind(kinds, start, h+1, mdSyntax)
			fillKind(kinds, h+1, n, mdHeading)
			applyInlineCode(runes, kinds, h+1)
			return kinds
		}
	}

	// Blockquote: > ...
	if runes[start] == '>' && (start+1 == n || runes[start+1] == ' ') {
		kinds[start] = mdBullet
		bodyStart := min(n, start+2)
		fillKind(kinds, bodyStart, n, mdQuote)
		applyInlineMarkdown(runes, kinds, bodyStart)
		return kinds
	}

	// Unordered list (- , * , + ) with optional task checkbox ([ ] / [x] ).
	if (runes[start] == '-' || runes[start] == '*' || runes[start] == '+') && start+1 < n && runes[start+1] == ' ' {
		kinds[start] = mdBullet
		bodyStart := start + 2
		if bodyStart+3 < n && runes[bodyStart] == '[' &&
			(runes[bodyStart+1] == ' ' || runes[bodyStart+1] == 'x' || runes[bodyStart+1] == 'X') &&
			runes[bodyStart+2] == ']' && runes[bodyStart+3] == ' ' {
			fillKind(kinds, bodyStart, bodyStart+3, mdBullet)
			bodyStart += 4
		}
		applyInlineMarkdown(runes, kinds, bodyStart)
		return kinds
	}

	// Ordered list (1. , 23. ).
	if unicode.IsDigit(runes[start]) {
		d := start
		for d < n && unicode.IsDigit(runes[d]) {
			d++
		}
		if d+1 < n && (runes[d] == '.' || runes[d] == ')') && runes[d+1] == ' ' {
			fillKind(kinds, start, d+1, mdBullet)
			applyInlineMarkdown(runes, kinds, d+2)
			return kinds
		}
	}

	applyInlineMarkdown(runes, kinds, start)
	return kinds
}

func isHorizontalRule(s string) bool {
	if len(s) < 3 {
		return false
	}
	ch := s[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ch {
			count++
		} else if s[i] != ' ' {
			return false
		}
	}
	return count >= 3
}

func applyInlineCode(runes []rune, kinds []mdKind, from int) {
	n := len(runes)
	for i := from; i < n; i++ {
		if runes[i] != '`' {
			continue
		}
		if end := findRune(runes, '`', i+1); end > i+1 {
			kinds[i] = mdSyntax
			fillKind(kinds, i+1, end, mdCode)
			kinds[end] = mdSyntax
			i = end
		}
	}
}

func applyInlineMarkdown(runes []rune, kinds []mdKind, from int) {
	n := len(runes)
	for i := from; i < n; i++ {
		switch runes[i] {
		case '`':
			if end := findRune(runes, '`', i+1); end > i+1 {
				kinds[i] = mdSyntax
				fillKind(kinds, i+1, end, mdCode)
				kinds[end] = mdSyntax
				i = end
			}
		case '[':
			closeBracket := findRune(runes, ']', i+1)
			if closeBracket > i+1 && closeBracket+1 < n && runes[closeBracket+1] == '(' {
				if closeParen := findRune(runes, ')', closeBracket+2); closeParen > closeBracket+2 {
					kinds[i] = mdSyntax
					fillKind(kinds, i+1, closeBracket, mdLink)
					fillKind(kinds, closeBracket, closeParen+1, mdSyntax)
					i = closeParen
				}
			}
		case '*', '_':
			ch := runes[i]
			// Avoid highlighting mid-word underscores like foo_bar_baz.
			if ch == '_' && i > 0 && isWordRune(runes[i-1]) {
				continue
			}
			// Count delimiter length (1..3).
			dlen := 1
			for dlen < 3 && i+dlen < n && runes[i+dlen] == ch {
				dlen++
			}
			if i+dlen >= n || runes[i+dlen] == ' ' {
				i += dlen - 1
				continue
			}
			end := findClosingDelim(runes, ch, dlen, i+dlen)
			if end > i+dlen {
				if ch == '_' && end+dlen < n && isWordRune(runes[end+dlen]) {
					i += dlen - 1
					continue
				}
				spanKind := mdItalic
				if dlen == 2 {
					spanKind = mdBold
				} else if dlen == 3 {
					spanKind = mdBoldItalic
				}
				fillKind(kinds, i, i+dlen, mdSyntax)
				fillKind(kinds, i+dlen, end, spanKind)
				fillKind(kinds, end, end+dlen, mdSyntax)
				i = end + dlen - 1
			}
		}
	}
}

func findRune(runes []rune, target rune, from int) int {
	for i := from; i < len(runes); i++ {
		if runes[i] == target {
			return i
		}
	}
	return -1
}

func findClosingDelim(runes []rune, ch rune, dlen, from int) int {
	n := len(runes)
	for i := from; i+dlen <= n; i++ {
		if runes[i] != ch || runes[i-1] == ' ' {
			continue
		}
		match := true
		for j := 1; j < dlen; j++ {
			if runes[i+j] != ch {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func fillKind(kinds []mdKind, from, to int, k mdKind) {
	for i := from; i < to; i++ {
		kinds[i] = k
	}
}

func mdStyleFor(k mdKind) lipgloss.Style {
	switch k {
	case mdSyntax:
		return styleMDSyntax
	case mdHeading:
		return styleMDHeading
	case mdBold:
		return styleMDBold
	case mdItalic:
		return styleMDItalic
	case mdBoldItalic:
		return styleMDBoldItalic
	case mdCode:
		return styleMDCode
	case mdQuote:
		return styleMDQuote
	case mdBullet:
		return styleMDBullet
	case mdLink:
		return styleMDLink
	default:
		return lipgloss.NewStyle()
	}
}

func renderStyledRunes(runes []rune, kinds []mdKind, cursorIdx int, cursorRaw string) string {
	var b strings.Builder
	n := len(runes)
	for i := 0; i < n; {
		if i == cursorIdx {
			b.WriteString(cursorRaw)
			i++
			continue
		}
		k := kinds[i]
		j := i + 1
		for j < n && j != cursorIdx && kinds[j] == k {
			j++
		}
		seg := string(runes[i:j])
		if k == mdPlain {
			b.WriteString(seg)
		} else {
			b.WriteString(mdStyleFor(k).Render(seg))
		}
		i = j
	}
	return b.String()
}
