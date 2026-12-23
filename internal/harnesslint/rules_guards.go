package harnesslint

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	pathpkg "path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

var (
	unixUserPathRE          = regexp.MustCompile(`(?:^|[\s"'` + "`" + `(\[=:*_<>]|file://|vscode://file|/mnt/[a-zA-Z])(/(?:Users|home)/([^\s"'` + "`" + `)\]/\\:]+)/[^\s"'` + "`" + `)\]:]*)`)
	windowsUserPathRE       = regexp.MustCompile(`(?i)(?:^|[\s"'` + "`" + `(\[=:*_<>]|file:///)([A-Z]:(?:\\\\|\\|/)Users(?:\\\\|\\|/)([^\s"'` + "`" + `)\]/\\]+)(?:\\\\|\\|/)[^\s"'` + "`" + `)\]]*)`)
	windowsDoubleQuotedRE   = regexp.MustCompile(`(?i)"([A-Z]:(?:\\\\|\\|/)Users(?:\\\\|\\|/)([^"/\\\r\n]+)(?:\\\\|\\|/)[^"\r\n]*)"`)
	windowsSingleQuotedRE   = regexp.MustCompile(`(?i)'([A-Z]:(?:\\\\|\\|/)Users(?:\\\\|\\|/)([^'/\\\r\n]+)(?:\\\\|\\|/)[^'\r\n]*)'`)
	windowsBacktickQuotedRE = regexp.MustCompile("(?i)`([A-Z]:(?:\\\\\\\\|\\\\|/)Users(?:\\\\\\\\|\\\\|/)([^`/\\\\\\r\\n]+)(?:\\\\\\\\|\\\\|/)[^`\\r\\n]*)`")
	worktreePathRE          = regexp.MustCompile(`(?:^|[\s"'` + "`" + `(\[=:*_<>/\\])((?:\.{1,2}[/\\])?(?:\.(?:claude|codex|t3|cursor|git)[/\\]worktrees|\.worktrees)[/\\]([^\s"'` + "`" + `)\]/\\]+)(?:[/\\][^\s"'` + "`" + `)\]]*)?)`)
)

func checkGuards(ws contract.WorkspaceFS, idx *repoIndex) ([]contract.Finding, error) {
	cfg := idx.cfg
	var findings []contract.Finding

	if cfg.contextBudget.Level != contract.SeverityOff {
		f, err := checkContextBudget(ws, idx, cfg.contextBudget)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f...)
	}

	if cfg.machinePaths.Level != contract.SeverityOff {
		f, err := checkMachinePaths(ws, idx, cfg.machinePaths.Level)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f...)
	}

	if cfg.repoHygiene.Level != contract.SeverityOff {
		f, err := checkRepoHygiene(ws, idx, cfg.repoHygiene.Level)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f...)
	}

	return findings, nil
}

func countLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Count(s, "\n") + 1
}

func checkContextBudget(ws contract.WorkspaceFS, idx *repoIndex, cfg contextBudgetRuleConfig) ([]contract.Finding, error) {
	var findings []contract.Finding

	for _, file := range idx.files {
		if file.IsBrokenSymlink || !file.IsRegular || file.IsSymlink || file.Name != "AGENTS.md" {
			continue
		}
		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		lines := countLines(data)
		chars := utf8.RuneCount(data)
		if cfg.MaxLines > 0 && lines > cfg.MaxLines {
			findings = append(findings, contract.Finding{
				Path:     file.Path,
				Rule:     "agents-context-budget",
				Severity: cfg.Level,
				Message:  fmt.Sprintf("AGENTS.md has %d lines, exceeding maxLines (%d)", lines, cfg.MaxLines),
				Hint:     "Keep AGENTS.md concise by moving detailed reference material to linked docs.",
			})
		}
		if cfg.MaxChars > 0 && chars > cfg.MaxChars {
			findings = append(findings, contract.Finding{
				Path:     file.Path,
				Rule:     "agents-context-budget",
				Severity: cfg.Level,
				Message:  fmt.Sprintf("AGENTS.md has %d chars, exceeding maxChars (%d)", chars, cfg.MaxChars),
				Hint:     "Trim AGENTS.md or split deep details into linked docs.",
			})
		}
	}

	return findings, nil
}

func isMachinePathTarget(rel string) bool {
	ext := strings.ToLower(pathpkg.Ext(rel))
	if ext == ".md" || ext == ".mdx" {
		return true
	}
	base := pathpkg.Base(rel)
	if base == ".mcp.json" || base == ".cursorrules" || base == "opencode.json" {
		return true
	}
	for _, seg := range strings.Split(pathpkg.Dir(rel), "/") {
		switch seg {
		case ".claude", ".codex", ".cursor", ".gemini":
			return true
		}
	}
	return false
}

func isPlaceholderUser(raw string) bool {
	if raw == "" {
		return true
	}
	if strings.ContainsAny(raw, "<>{}$") {
		return true
	}
	trimmed := strings.TrimRight(strings.TrimSpace(raw), ".,;:")
	if trimmed == "" || strings.HasPrefix(trimmed, ".") {
		return true
	}
	lower := strings.ToLower(trimmed)
	switch lower {
	case "username", "yourname", "your-name", "your_name", "name", "you", "example", "me", "shared":
		return true
	}
	return false
}

func isPlaceholderWorktree(raw string) bool {
	if raw == "" {
		return true
	}
	if strings.ContainsAny(raw, "<>{}$") {
		return true
	}
	trimmed := strings.TrimRight(strings.TrimSpace(raw), ".,;:")
	return trimmed == "" || strings.HasPrefix(trimmed, ".")
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func isASCIIWord(b byte) bool {
	return isASCIIAlpha(b) || (b >= '0' && b <= '9') || b == '_'
}

func insideHTTPURL(line string, idx int) bool {
	j := idx
	for j > 0 {
		ch := line[j-1]
		if ch == ' ' || ch == '\t' || ch == '"' || ch == '\'' || ch == '`' || ch == '(' || ch == '[' || ch == '<' || ch == '=' {
			break
		}
		j--
	}
	prefix := strings.ToLower(line[j:idx])
	return strings.HasPrefix(prefix, "http://") || strings.HasPrefix(prefix, "https://")
}

func checkMachinePaths(ws contract.WorkspaceFS, idx *repoIndex, sev contract.Severity) ([]contract.Finding, error) {
	var findings []contract.Finding

	for _, file := range idx.files {
		if file.IsBrokenSymlink || !file.IsRegular || file.IsSymlink || file.Size > 2*1024*1024 || !isMachinePathTarget(file.Path) {
			continue
		}
		data, err := ws.ReadFile(file.Path)
		if err != nil {
			if os.IsPermission(err) {
				continue
			}
			return nil, err
		}
		if isBinaryBytes(data) {
			continue
		}
		for i, rawLine := range strings.Split(string(data), "\n") {
			line := strings.TrimRight(rawLine, "\r")
			lineNum := i + 1
			seenOnLine := make(map[string]bool)

			for _, loc := range unixUserPathRE.FindAllStringSubmatchIndex(line, -1) {
				matchStart := loc[2]
				if insideHTTPURL(line, matchStart) {
					continue
				}
				if matchStart >= 2 && line[matchStart-1] == ':' && isASCIIAlpha(line[matchStart-2]) &&
					(matchStart == 2 || !isASCIIWord(line[matchStart-3])) &&
					strings.HasPrefix(strings.ToLower(line[matchStart:]), "/users/") {
					continue
				}
				fullMatch := strings.TrimRight(line[loc[2]:loc[3]], ".,;:")
				user := line[loc[4]:loc[5]]
				if isPlaceholderUser(user) || seenOnLine[fullMatch] {
					continue
				}
				seenOnLine[fullMatch] = true
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Line:     lineNum,
					Rule:     "machine-path",
					Severity: sev,
					Message:  fmt.Sprintf("machine-specific user path found: %s", fullMatch),
					Hint:     "Replace absolute user paths with repository-relative paths or placeholders like <user>.",
				})
			}

			for _, re := range []*regexp.Regexp{windowsDoubleQuotedRE, windowsSingleQuotedRE, windowsBacktickQuotedRE, windowsUserPathRE} {
				for _, loc := range re.FindAllStringSubmatchIndex(line, -1) {
					if insideHTTPURL(line, loc[2]) {
						continue
					}
					fullMatch := strings.TrimRight(line[loc[2]:loc[3]], ".,;:")
					user := line[loc[4]:loc[5]]
					if isPlaceholderUser(user) || seenOnLine[fullMatch] {
						continue
					}
					seenOnLine[fullMatch] = true
					findings = append(findings, contract.Finding{
						Path:     file.Path,
						Line:     lineNum,
						Rule:     "machine-path",
						Severity: sev,
						Message:  fmt.Sprintf("machine-specific Windows user path found: %s", fullMatch),
						Hint:     "Replace absolute user paths with repository-relative paths.",
					})
				}
			}

			for _, loc := range worktreePathRE.FindAllStringSubmatchIndex(line, -1) {
				if insideHTTPURL(line, loc[2]) {
					continue
				}
				fullMatch := strings.TrimRight(line[loc[2]:loc[3]], ".,;:")
				wtName := line[loc[4]:loc[5]]
				if isPlaceholderWorktree(wtName) || seenOnLine[fullMatch] {
					continue
				}
				seenOnLine[fullMatch] = true
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Line:     lineNum,
					Rule:     "machine-path",
					Severity: sev,
					Message:  fmt.Sprintf("local worktree path found: %s", fullMatch),
					Hint:     "Replace worktree-specific paths with repository-relative paths.",
				})
			}
		}
	}
	return findings, nil
}

func checkRepoHygiene(ws contract.WorkspaceFS, idx *repoIndex, sev contract.Severity) ([]contract.Finding, error) {
	var findings []contract.Finding

	for _, file := range idx.files {
		if file.IsBrokenSymlink {
			findings = append(findings, contract.Finding{
				Path:     file.Path,
				Rule:     "broken-symlink",
				Severity: sev,
				Message:  fmt.Sprintf("broken symlink: %s", file.Path),
				Hint:     "Remove the dangling symlink or point it to an existing target.",
			})
			continue
		}
		if !file.IsRegular || file.IsSymlink {
			continue
		}

		conflictLines, err := scanConflictBlocks(ws, file.Path)
		if err != nil {
			if os.IsPermission(err) {
				continue
			}
			return nil, err
		}
		for _, lineNum := range conflictLines {
			findings = append(findings, contract.Finding{
				Path:     file.Path,
				Line:     lineNum,
				Rule:     "merge-conflict-marker",
				Severity: sev,
				Message:  "unresolved Git merge conflict block found",
				Hint:     "Resolve the merge conflict and remove all conflict markers.",
			})
		}
	}

	return findings, nil
}

type conflictFrame struct {
	startLine int
	width     int
	sawSep    bool
}

const (
	maxConflictLineKeep = 512
	maxConflictStack    = 64
)

func scanConflictBlocks(ws contract.WorkspaceFS, rel string) ([]int, error) {
	f, err := ws.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var sniff [512]byte
	n, readErr := io.ReadFull(f, sniff[:])
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return nil, readErr
	}
	head := sniff[:n]
	if len(head) == 0 {
		return nil, nil
	}

	var reader io.Reader
	switch {
	case len(head) >= 2 && head[0] == 0xFF && head[1] == 0xFE:
		if utf16HeadLooksBinary(head[2:], binary.LittleEndian) {
			return nil, nil
		}
		reader = newUTF16StreamReader(io.MultiReader(bytes.NewReader(head[2:]), f), binary.LittleEndian)
	case len(head) >= 2 && head[0] == 0xFE && head[1] == 0xFF:
		if utf16HeadLooksBinary(head[2:], binary.BigEndian) {
			return nil, nil
		}
		reader = newUTF16StreamReader(io.MultiReader(bytes.NewReader(head[2:]), f), binary.BigEndian)
	default:
		if isBinaryBytes(head) {
			return nil, nil
		}
		reader = io.MultiReader(bytes.NewReader(head), f)
	}

	ext := strings.ToLower(pathpkg.Ext(rel))
	isMarkdown := ext == ".md" || ext == ".mdx"

	br := bufio.NewReaderSize(reader, 32*1024)
	lineNum := 0
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	var stack []conflictFrame
	var conflictLines []int

	for {
		line, truncated, ok, err := readBoundedLine(br, maxConflictLineKeep)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		lineNum++
		if lineNum == 1 {
			line = strings.TrimPrefix(line, "\uFEFF")
		}

		if isMarkdown && len(stack) == 0 {
			if !inFence {
				if !truncated {
					if ch, fl, opened := openFenceLine(line); opened {
						inFence = true
						fenceChar = ch
						fenceLen = fl
						continue
					}
				}
			} else {
				if !truncated && closeFenceLine(line, fenceChar, fenceLen) {
					inFence = false
				}
				continue
			}
		}

		if w, opened := conflictMarkerWidth(line, '<', truncated); opened {
			if len(stack) >= maxConflictStack {
				stack = stack[1:]
			}
			stack = append(stack, conflictFrame{startLine: lineNum, width: w})
			continue
		}

		if len(stack) > 0 {
			if !truncated && len(line) >= 7 && isAllByte(line, '=') {
				for k := len(stack) - 1; k >= 0; k-- {
					if stack[k].width == len(line) && !stack[k].sawSep {
						stack[k].sawSep = true
						break
					}
				}
				continue
			}
			if w, closed := conflictMarkerWidth(line, '>', truncated); closed {
				for k := len(stack) - 1; k >= 0; k-- {
					if stack[k].width == w && stack[k].sawSep {
						conflictLines = append(conflictLines, stack[k].startLine)
						stack = stack[:k]
						break
					}
				}
			}
		}
	}

	sort.Ints(conflictLines)
	return conflictLines, nil
}

func readBoundedLine(br *bufio.Reader, maxKeep int) (line string, truncated bool, ok bool, err error) {
	var buf []byte
	gotAny := false
	for {
		part, isPrefix, rerr := br.ReadLine()
		if len(part) > 0 || isPrefix || rerr == nil {
			gotAny = true
		}
		if len(part) > 0 {
			if len(buf) < maxKeep {
				need := maxKeep - len(buf)
				if len(part) > need {
					buf = append(buf, part[:need]...)
					truncated = true
				} else {
					buf = append(buf, part...)
				}
			} else {
				truncated = true
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				if gotAny {
					return string(buf), truncated, true, nil
				}
				return "", false, false, nil
			}
			return "", false, false, rerr
		}
		if !isPrefix {
			return string(buf), truncated, true, nil
		}
	}
}

func conflictMarkerWidth(line string, ch byte, truncated bool) (int, bool) {
	n := 0
	for n < len(line) && line[n] == ch {
		n++
	}
	if n < 7 {
		return 0, false
	}
	if n == len(line) {
		return n, !truncated
	}
	if line[n] == ' ' || line[n] == '\t' {
		return n, true
	}
	return 0, false
}

func isAllByte(line string, ch byte) bool {
	for i := 0; i < len(line); i++ {
		if line[i] != ch {
			return false
		}
	}
	return len(line) > 0
}

func isBinaryBytes(data []byte) bool {
	limit := len(data)
	if limit > 512 {
		limit = 512
	}
	for i := 0; i < limit; i++ {
		if data[i] == 0 {
			return true
		}
	}
	return false
}

func utf16HeadLooksBinary(b []byte, order binary.ByteOrder) bool {
	n := len(b) / 2
	for i := 0; i < n; i++ {
		if order.Uint16(b[2*i:2*i+2]) == 0 {
			return true
		}
	}
	return false
}

type utf16StreamReader struct {
	src        io.Reader
	order      binary.ByteOrder
	rawBuf     [8192]byte
	carry      byte
	hasCarry   bool
	pendingBuf []byte
	pendingOff int
	eof        bool
	highSurr   uint16
	hasHigh    bool
}

func newUTF16StreamReader(src io.Reader, order binary.ByteOrder) *utf16StreamReader {
	return &utf16StreamReader{src: src, order: order}
}

func (r *utf16StreamReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for r.pendingOff >= len(r.pendingBuf) {
		r.pendingBuf = r.pendingBuf[:0]
		r.pendingOff = 0
		if r.eof {
			return 0, io.EOF
		}
		start := 0
		if r.hasCarry {
			r.rawBuf[0] = r.carry
			r.hasCarry = false
			start = 1
		}
		n, err := r.src.Read(r.rawBuf[start:])
		total := start + n
		if err != nil && err != io.EOF {
			return 0, err
		}
		if err == io.EOF {
			r.eof = true
		}
		even := total &^ 1
		if total%2 == 1 && !r.eof {
			r.carry = r.rawBuf[total-1]
			r.hasCarry = true
		}
		var enc [utf8.UTFMax]byte
		for i := 0; i < even; i += 2 {
			u := r.order.Uint16(r.rawBuf[i : i+2])
			if r.hasHigh {
				r.hasHigh = false
				if u >= 0xDC00 && u <= 0xDFFF {
					rn := utf16.DecodeRune(rune(r.highSurr), rune(u))
					k := utf8.EncodeRune(enc[:], rn)
					r.pendingBuf = append(r.pendingBuf, enc[:k]...)
					continue
				}
				k := utf8.EncodeRune(enc[:], utf8.RuneError)
				r.pendingBuf = append(r.pendingBuf, enc[:k]...)
			}
			if u >= 0xD800 && u <= 0xDBFF {
				r.highSurr = u
				r.hasHigh = true
				continue
			}
			rn := rune(u)
			if u >= 0xDC00 && u <= 0xDFFF {
				rn = utf8.RuneError
			}
			k := utf8.EncodeRune(enc[:], rn)
			r.pendingBuf = append(r.pendingBuf, enc[:k]...)
		}
		if r.eof && r.hasHigh {
			r.hasHigh = false
			k := utf8.EncodeRune(enc[:], utf8.RuneError)
			r.pendingBuf = append(r.pendingBuf, enc[:k]...)
		}
		if len(r.pendingBuf) == 0 && r.eof {
			return 0, io.EOF
		}
	}

	copied := copy(p, r.pendingBuf[r.pendingOff:])
	r.pendingOff += copied
	return copied, nil
}
