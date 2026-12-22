package harnesslint

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type markdownLink struct {
	Line   int
	Raw    string
	Target string
	Anchor string
}

type includeDirective struct {
	Line   int
	Target string
}

type inlineCodeSpan struct {
	Line  int
	Value string
}

type codeFenceBlock struct {
	StartLine int
	Lang      string
	Lines     []string
}

type parsedMarkdown struct {
	Links      []markdownLink
	Includes   []includeDirective
	InlineCode []inlineCodeSpan
	Headings   map[string]bool
	Fences     []codeFenceBlock
}

var (
	refDefRE  = regexp.MustCompile(`^\s*\[([^\]]+)\]:\s*(\S+)(?:\s+.*)?$`)
	headingRE = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.+?)\s*#*\s*$`)
)

func parseMarkdown(content string) parsedMarkdown {
	out := parsedMarkdown{
		Headings: make(map[string]bool),
	}
	lines := strings.Split(content, "\n")

	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	var curFence *codeFenceBlock

	headingCounts := make(map[string]int)

	for i, rawLine := range lines {
		lineNum := i + 1
		line := strings.TrimRight(rawLine, "\r")
		trimmed := strings.TrimSpace(line)

		if !inFence {
			if ch, n, lang, ok := openFence(trimmed); ok {
				inFence = true
				fenceChar = ch
				fenceLen = n
				curFence = &codeFenceBlock{StartLine: lineNum, Lang: strings.ToLower(lang)}
				continue
			}
		} else {
			if closeFence(trimmed, fenceChar, fenceLen) {
				if curFence != nil {
					out.Fences = append(out.Fences, *curFence)
					curFence = nil
				}
				inFence = false
				continue
			}
			if curFence != nil {
				curFence.Lines = append(curFence.Lines, line)
			}
			continue
		}

		if m := headingRE.FindStringSubmatch(line); m != nil {
			base := slugifyHeading(m[1])
			if base != "" {
				slug := base
				if count := headingCounts[base]; count > 0 {
					slug = base + "-" + strconv.Itoa(count)
				}
				headingCounts[base]++
				out.Headings[slug] = true
			}
		}

		if strings.HasPrefix(trimmed, "@") && !strings.ContainsAny(trimmed, " \t") && len(trimmed) > 1 {
			target := strings.TrimPrefix(trimmed, "@")
			if looksLikeIncludeTarget(target) {
				out.Includes = append(out.Includes, includeDirective{Line: lineNum, Target: target})
			}
		}

		if m := refDefRE.FindStringSubmatch(line); m != nil {
			target, anchor := splitLinkTarget(m[2])
			out.Links = append(out.Links, markdownLink{
				Line:   lineNum,
				Raw:    m[2],
				Target: target,
				Anchor: anchor,
			})
			continue
		}

		stripped, codes := extractInlineCode(line)
		for _, c := range codes {
			out.InlineCode = append(out.InlineCode, inlineCodeSpan{Line: lineNum, Value: c})
		}
		for _, rawTarget := range extractInlineLinks(stripped) {
			target, anchor := splitLinkTarget(rawTarget)
			out.Links = append(out.Links, markdownLink{
				Line:   lineNum,
				Raw:    rawTarget,
				Target: target,
				Anchor: anchor,
			})
		}
	}

	if curFence != nil {
		out.Fences = append(out.Fences, *curFence)
	}
	return out
}

func openFence(trimmed string) (byte, int, string, bool) {
	if len(trimmed) < 3 {
		return 0, 0, "", false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	rest := strings.TrimSpace(trimmed[n:])
	if ch == '`' && strings.Contains(rest, "`") {
		return 0, 0, "", false
	}
	fields := strings.Fields(rest)
	lang := ""
	if len(fields) > 0 {
		lang = fields[0]
	}
	return ch, n, lang, true
}

func closeFence(trimmed string, ch byte, minLen int) bool {
	if len(trimmed) < minLen {
		return false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	return n >= minLen && strings.TrimSpace(trimmed[n:]) == ""
}

func extractInlineCode(line string) (string, []string) {
	var out strings.Builder
	var codes []string
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			out.WriteByte(line[i])
			i++
			continue
		}
		tickStart := i
		for i < len(line) && line[i] == '`' {
			i++
		}
		tickCount := i - tickStart
		closeIdx := findClosingTicks(line, i, tickCount)
		if closeIdx < 0 {
			out.WriteString(line[tickStart:i])
			continue
		}
		code := line[i:closeIdx]
		codes = append(codes, code)
		out.WriteByte(' ')
		i = closeIdx + tickCount
	}
	return out.String(), codes
}

func findClosingTicks(s string, from, count int) int {
	for i := from; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		start := i
		for i < len(s) && s[i] == '`' {
			i++
		}
		if i-start == count {
			return start
		}
	}
	return -1
}

func extractInlineLinks(line string) []string {
	var targets []string
	for i := 0; i < len(line); i++ {
		if line[i] != '[' {
			continue
		}
		depth := 1
		j := i + 1
		for j < len(line) && depth > 0 {
			switch line[j] {
			case '\\':
				j++
			case '[':
				depth++
			case ']':
				depth--
			}
			j++
		}
		if depth != 0 || j >= len(line) || line[j] != '(' {
			continue
		}
		k := j + 1
		parenDepth := 1
		inAngle := false
		for k < len(line) && parenDepth > 0 {
			switch line[k] {
			case '\\':
				k++
			case '<':
				inAngle = true
			case '>':
				inAngle = false
			case '(':
				if !inAngle {
					parenDepth++
				}
			case ')':
				if !inAngle {
					parenDepth--
				}
			}
			k++
		}
		if parenDepth != 0 {
			continue
		}
		raw := strings.TrimSpace(line[j+1 : k-1])
		if raw != "" {
			targets = append(targets, raw)
		}
		i = k - 1
	}
	return targets
}

func splitLinkTarget(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "<") {
		if end := strings.Index(s, ">"); end > 0 {
			s = s[1:end]
		}
	} else {
		for i := 0; i < len(s); i++ {
			if s[i] == ' ' || s[i] == '\t' {
				s = s[:i]
				break
			}
		}
	}
	s = strings.TrimSpace(s)

	anchor := ""
	if idx := strings.Index(s, "#"); idx >= 0 {
		anchor = s[idx+1:]
		s = s[:idx]
	}
	if idx := strings.Index(s, "?"); idx >= 0 {
		s = s[:idx]
	}
	if unescaped, err := url.PathUnescape(s); err == nil {
		s = unescaped
	}
	return strings.TrimSpace(s), strings.TrimSpace(anchor)
}

func isExternalURI(target string) bool {
	lower := strings.ToLower(strings.TrimSpace(target))
	for _, scheme := range []string{"http://", "https://", "mailto:", "tel:", "data:", "file:"} {
		if strings.HasPrefix(lower, scheme) {
			return true
		}
	}
	return false
}

func looksLikeIncludeTarget(target string) bool {
	if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") || strings.HasPrefix(target, "/") {
		return true
	}
	return strings.Contains(target, ".")
}

func slugifyHeading(text string) string {
	text = strings.TrimSpace(strings.ToLower(text))
	var b strings.Builder
	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '-':
			b.WriteRune('-')
		}
	}
	return b.String()
}
