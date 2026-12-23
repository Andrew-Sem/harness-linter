package harnesslint

import (
	"html"
	"net/url"
	pathpkg "path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type markdownLink struct {
	Line          int
	Raw           string
	Target        string
	Anchor        string
	HasPlainQuery bool
}

type includeDirective struct {
	Line   int
	Target string
}

type parsedMarkdown struct {
	Links    []markdownLink
	Includes []includeDirective
	Headings map[string]bool
}

var (
	rfc3986Scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	mdEngine      = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList))
)

func parseMarkdown(content string) parsedMarkdown {
	out := parsedMarkdown{
		Headings: make(map[string]bool),
	}
	src := neutralizePathologicalLinkLines([]byte(content))
	lineStarts := computeLineStarts(src)
	lineAt := func(offset int) int {
		if offset <= 0 {
			return 1
		}
		idx := sort.Search(len(lineStarts), func(i int) bool {
			return lineStarts[i] > offset
		})
		if idx <= 0 {
			return 1
		}
		return idx
	}

	doc := mdEngine.Parser().Parse(text.NewReader(src))

	usedSlugs := make(map[string]bool)
	nextSuffix := make(map[string]int)
	addHeading := func(raw string) {
		base := slugifyHeadingText(raw)
		if base == "" {
			return
		}
		slug := base
		if usedSlugs[slug] {
			n := nextSuffix[base]
			if n < 1 {
				n = 1
			}
			for {
				cand := base + "-" + strconv.Itoa(n)
				n++
				if !usedSlugs[cand] {
					slug = cand
					nextSuffix[base] = n
					break
				}
			}
		} else if nextSuffix[base] < 1 {
			nextSuffix[base] = 1
		}
		usedSlugs[slug] = true
		out.Headings[slug] = true
	}

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Heading:
			addHeading(extractHeadingVisibleText(node, src))
		case *ast.Link:
			rawDest := string(node.Destination)
			target, anchor, hasPlain := splitLinkTarget(rawDest)
			out.Links = append(out.Links, markdownLink{
				Line:          lineAt(nodeStartOffset(node)),
				Raw:           rawDest,
				Target:        target,
				Anchor:        anchor,
				HasPlainQuery: hasPlain,
			})
		case *ast.Image:
			rawDest := string(node.Destination)
			target, anchor, hasPlain := splitLinkTarget(rawDest)
			out.Links = append(out.Links, markdownLink{
				Line:          lineAt(nodeStartOffset(node)),
				Raw:           rawDest,
				Target:        target,
				Anchor:        anchor,
				HasPlainQuery: hasPlain,
			})
		case *ast.Paragraph:
			if !insideBlockquote(node) {
				extractBlockIncludes(node, src, lineAt, &out.Includes)
			}
		case *ast.TextBlock:
			if !insideBlockquote(node) {
				extractBlockIncludes(node, src, lineAt, &out.Includes)
			}
		}
		return ast.WalkContinue, nil
	})

	return out
}

func computeLineStarts(src []byte) []int {
	starts := []int{0}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func neutralizePathologicalLinkLines(src []byte) []byte {
	const (
		longLineThreshold  = 4096
		maxInlineOpenCount = 64
		maxParenNesting    = 32
	)
	var out []byte
	start := 0
	for start < len(src) {
		end := start
		for end < len(src) && src[end] != '\n' {
			end++
		}
		if end-start >= longLineThreshold {
			line := src[start:end]
			if countLinkOpeners(line) > maxInlineOpenCount {
				if out == nil {
					out = make([]byte, len(src))
					copy(out, src)
				}
				neutralizeLineParens(out[start:end], maxParenNesting)
			}
		}
		start = end + 1
	}
	if out != nil {
		return out
	}
	return src
}

func countLinkOpeners(line []byte) int {
	n := 0
	for i := 0; i+1 < len(line); i++ {
		if line[i] == ']' && line[i+1] == '(' {
			n++
		}
	}
	return n
}

func neutralizeLineParens(line []byte, maxDepth int) {
	type parenEntry struct {
		pos       int
		afterBrak bool
	}
	var stack []parenEntry
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '\\' && i+1 < len(line) {
			i++
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if (ch == '"' || ch == '\'') && i > 0 && (line[i-1] == ' ' || line[i-1] == '\t') {
			quote = ch
			continue
		}
		if ch == '(' {
			afterBrak := i > 0 && line[i-1] == ']'
			if len(stack) >= maxDepth {
				oldest := stack[0]
				stack = stack[1:]
				if oldest.afterBrak && oldest.pos+1 < len(line) && line[oldest.pos+1] != ' ' && line[oldest.pos+1] != '\t' && line[oldest.pos+1] != '\r' {
					line[oldest.pos] = ' '
				}
			}
			stack = append(stack, parenEntry{pos: i, afterBrak: afterBrak})
		} else if ch == ')' && len(stack) > 0 {
			stack = stack[:len(stack)-1]
		}
	}
	for _, entry := range stack {
		if entry.afterBrak && entry.pos+1 < len(line) && line[entry.pos+1] != ' ' && line[entry.pos+1] != '\t' && line[entry.pos+1] != '\r' {
			line[entry.pos] = ' '
		}
	}
}

func nodeStartOffset(n ast.Node) int {
	if off, ok := firstDescendantOffset(n); ok {
		return off
	}
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Type() == ast.TypeBlock && p.Lines() != nil && p.Lines().Len() > 0 {
			return p.Lines().At(0).Start
		}
	}
	return 0
}

func firstDescendantOffset(n ast.Node) (int, bool) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch cn := c.(type) {
		case *ast.Text:
			return cn.Segment.Start, true
		case *ast.RawHTML:
			if cn.Segments.Len() > 0 {
				return cn.Segments.At(0).Start, true
			}
		default:
			if off, ok := firstDescendantOffset(c); ok {
				return off, true
			}
		}
	}
	return 0, false
}

func nodeOffsetBounds(n ast.Node) (int, int, bool) {
	minOff := -1
	maxOff := -1
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch cn := cur.(type) {
		case *ast.Text:
			if minOff < 0 || cn.Segment.Start < minOff {
				minOff = cn.Segment.Start
			}
			if cn.Segment.Stop > maxOff {
				maxOff = cn.Segment.Stop
			}
		case *ast.RawHTML:
			for i := 0; i < cn.Segments.Len(); i++ {
				seg := cn.Segments.At(i)
				if minOff < 0 || seg.Start < minOff {
					minOff = seg.Start
				}
				if seg.Stop > maxOff {
					maxOff = seg.Stop
				}
			}
		}
		return ast.WalkContinue, nil
	})
	if minOff < 0 {
		return 0, 0, false
	}
	return minOff, maxOff, true
}

func insideBlockquote(n ast.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == ast.KindBlockquote {
			return true
		}
	}
	return false
}

func extractBlockIncludes(block ast.Node, src []byte, lineAt func(int) int, out *[]includeDirective) {
	excludedLines := make(map[int]bool)
	_ = ast.Walk(block, func(cur ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || cur == block {
			return ast.WalkContinue, nil
		}
		switch cur.(type) {
		case *ast.CodeSpan, *ast.RawHTML:
			if minOff, maxOff, ok := nodeOffsetBounds(cur); ok {
				startLine := lineAt(minOff)
				endLine := lineAt(maxOff)
				if maxOff > minOff {
					endLine = lineAt(maxOff - 1)
				}
				for ln := startLine; ln <= endLine; ln++ {
					excludedLines[ln] = true
				}
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})

	lines := block.Lines()
	seenLine := make(map[int]bool)
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		lineNum := lineAt(seg.Start)
		if excludedLines[lineNum] || seenLine[lineNum] {
			continue
		}
		seenLine[lineNum] = true

		rawLine := strings.TrimSpace(strings.TrimRight(string(src[seg.Start:seg.Stop]), "\r\n"))
		if !strings.HasPrefix(rawLine, "@") || strings.ContainsAny(rawLine, " \t") || len(rawLine) <= 1 {
			continue
		}
		target := strings.TrimPrefix(rawLine, "@")
		if looksLikeIncludeTarget(target) {
			*out = append(*out, includeDirective{Line: lineNum, Target: target})
		}
	}
}

func extractHeadingVisibleText(h *ast.Heading, src []byte) string {
	var b strings.Builder
	var walk func(n ast.Node, inCode bool)
	walk = func(n ast.Node, inCode bool) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch cn := c.(type) {
			case *ast.RawHTML:
				continue
			case *ast.CodeSpan:
				walk(cn, true)
			case *ast.Text:
				val := cn.Segment.Value(src)
				if inCode {
					b.Write(val)
				} else {
					unesc := util.UnescapePunctuations(val)
					b.WriteString(html.UnescapeString(string(unesc)))
				}
				if cn.SoftLineBreak() || cn.HardLineBreak() {
					b.WriteByte(' ')
				}
			case *ast.String:
				if inCode {
					b.Write(cn.Value)
				} else {
					b.WriteString(html.UnescapeString(string(cn.Value)))
				}
			default:
				walk(c, inCode)
			}
		}
	}
	walk(h, false)
	return b.String()
}

func openFenceLine(line string) (byte, int, bool) {
	spaces := 0
	for spaces < len(line) && line[spaces] == ' ' {
		spaces++
	}
	if spaces > 3 || spaces >= len(line) {
		return 0, 0, false
	}
	rest := line[spaces:]
	ch := rest[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(rest) && rest[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	info := rest[n:]
	if ch == '`' && strings.Contains(info, "`") {
		return 0, 0, false
	}
	return ch, n, true
}

func closeFenceLine(line string, ch byte, minLen int) bool {
	spaces := 0
	for spaces < len(line) && line[spaces] == ' ' {
		spaces++
	}
	if spaces > 3 || spaces >= len(line) {
		return false
	}
	rest := line[spaces:]
	n := 0
	for n < len(rest) && rest[n] == ch {
		n++
	}
	return n >= minLen && strings.TrimSpace(rest[n:]) == ""
}

func splitLinkTarget(raw string) (target string, anchor string, hasPlainQuery bool) {
	s := strings.TrimSpace(raw)

	if idx := strings.Index(s, "#"); idx >= 0 {
		anchor = s[idx+1:]
		s = s[:idx]
	}
	if idx := strings.Index(s, "?"); idx >= 0 {
		query := s[idx+1:]
		for _, part := range strings.Split(query, "&") {
			if part == "plain=1" || strings.EqualFold(part, "plain=true") {
				hasPlainQuery = true
			}
		}
		s = s[:idx]
	}

	s = unescapeMarkdownPunctuation(s)
	if unescaped, err := url.PathUnescape(s); err == nil {
		s = unescaped
	}
	if anchor != "" {
		if unescaped, err := url.PathUnescape(anchor); err == nil {
			anchor = unescaped
		}
	}
	return strings.TrimSpace(s), strings.TrimSpace(anchor), hasPlainQuery
}

func unescapeMarkdownPunctuation(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && isEscapableLinkChar(s[i+1]) {
			b.WriteByte(s[i+1])
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isEscapableLinkChar(ch byte) bool {
	switch ch {
	case '(', ')', '[', ']', '<', '>', '_', '*', '~', '`', '"', '\'', '#', '?':
		return true
	}
	return false
}

func isExternalURI(target string) bool {
	t := strings.TrimSpace(target)
	if strings.HasPrefix(t, "//") {
		return true
	}
	return rfc3986Scheme.MatchString(t)
}

var knownIncludeExts = map[string]bool{
	".md":   true,
	".mdx":  true,
	".txt":  true,
	".json": true,
	".yaml": true,
	".yml":  true,
	".toml": true,
}

func looksLikeIncludeTarget(target string) bool {
	if target == "" {
		return false
	}
	if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, `.\`) || strings.HasPrefix(target, `..\`) {
		return true
	}
	if strings.Contains(target, "@") {
		return false
	}
	if strings.Contains(target, "/") || strings.Contains(target, `\`) {
		return true
	}
	return knownIncludeExts[strings.ToLower(pathpkg.Ext(target))]
}

func slugifyHeadingText(text string) string {
	s := strings.ToLower(strings.TrimSpace(text))
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '-':
			b.WriteRune('-')
		}
	}
	return b.String()
}
