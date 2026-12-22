package harnesslint

import (
	"encoding/json"
	"fmt"
	pathpkg "path"
	"regexp"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

var (
	macLinuxUserPathRE = regexp.MustCompile(`(?:^|[\s"'` + "`" + `(\[])(/(?:Users|home)/([A-Za-z0-9][A-Za-z0-9._-]*)(?:/[^\s"'` + "`" + `)\]]*)?)`)
	windowsUserPathRE  = regexp.MustCompile(`(?i)(?:^|[\s"'` + "`" + `(\[])([A-Z]:\\Users\\([A-Za-z0-9][A-Za-z0-9._-]*)(?:\\[^\s"'` + "`" + `)\]]*)?)`)
	worktreePathRE     = regexp.MustCompile(`(?:^|[\s"'` + "`" + `(\[])((?:\.claude/worktrees|\.worktrees)/([A-Za-z0-9][A-Za-z0-9._-]*)(?:/[^\s"'` + "`" + `)\]]*)?)`)

	justRecipeHeadRE = regexp.MustCompile(`^@?([A-Za-z_][A-Za-z0-9_-]*)(?:\s+[^:]*)?:(?:[^=]|$)`)
	makeTargetDefRE  = regexp.MustCompile(`(?m)^([A-Za-z0-9_.-]+)\s*:(?:[^=]|$)`)
	cmdJustRE        = regexp.MustCompile(`\bjust\s+([A-Za-z_][A-Za-z0-9_-]*)`)
	cmdNpmRunRE      = regexp.MustCompile(`\b(?:npm|pnpm)\s+run\s+([A-Za-z0-9_:@./-]+)`)
	cmdYarnScriptRE  = regexp.MustCompile(`\byarn\s+(?:run\s+)?([A-Za-z0-9_:@./-]+)`)
	cmdMakeRE        = regexp.MustCompile(`\bmake\s+([A-Za-z0-9_.-]+)`)

	conflictStartRE = regexp.MustCompile(`^<{7}\s`)
	conflictEndRE   = regexp.MustCompile(`^>{7}\s`)

	tsImportRE     = regexp.MustCompile(`(?:(?:import|export)\s+[^'"]*?\s+from\s+|^\s*\}?\s*from\s+|import\s+|require\s*\(\s*)['"]([^'"]+)['"]`)
	goImportLineRE = regexp.MustCompile(`(?m)^\s*(?:[A-Za-z0-9_.]+\s+)?"([^"]+)"`)
	goSingleImpRE  = regexp.MustCompile(`(?m)^\s*import\s+(?:[A-Za-z0-9_.]+\s+)?"([^"]+)"`)
	pyFromImportRE = regexp.MustCompile(`(?m)^\s*from\s+([A-Za-z0-9_.]+)\s+import\b`)
	pyImportRE     = regexp.MustCompile(`(?m)^\s*import\s+([A-Za-z0-9_.]+)`)
)

func checkGuards(ws contract.WorkspaceFS, idx *repoIndex) ([]contract.Finding, error) {
	cfg := idx.cfg
	var findings []contract.Finding

	if cfg.machinePaths.Level != contract.SeverityOff {
		f, err := checkMachinePaths(ws, idx, cfg.machinePaths.Level)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f...)
	}

	if cfg.staleCommands.Level != contract.SeverityOff {
		f, err := checkStaleCommands(ws, idx, cfg.staleCommands.Level)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f...)
	}

	if cfg.contextBudget.Level != contract.SeverityOff {
		f, err := checkContextBudget(ws, idx, cfg.contextBudget)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f...)
	}

	if cfg.agentTooling.Level != contract.SeverityOff {
		f, err := checkAgentTooling(ws, idx, cfg.agentTooling)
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

	if len(cfg.importBoundaries) > 0 {
		f, err := checkImportBoundaries(ws, idx, cfg.importBoundaries)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f...)
	}

	if len(cfg.customRules) > 0 {
		f, err := checkCustomRules(ws, idx, cfg.customRules)
		if err != nil {
			return nil, err
		}
		findings = append(findings, f...)
	}

	return findings, nil
}

func isMachinePathTarget(rel string) bool {
	ext := strings.ToLower(pathpkg.Ext(rel))
	if ext == ".md" {
		return true
	}
	return strings.HasPrefix(rel, ".claude/") || strings.HasPrefix(rel, ".agents/") || strings.HasPrefix(rel, ".codex/")
}

func isPlaceholderUser(user string) bool {
	lower := strings.ToLower(strings.TrimSpace(user))
	switch lower {
	case "user", "username", "yourname", "your-name", "name", "you", "example", "me":
		return true
	}
	return strings.ContainsAny(user, "<>{}$")
}

func checkMachinePaths(ws contract.WorkspaceFS, idx *repoIndex, sev contract.Severity) ([]contract.Finding, error) {
	var findings []contract.Finding

	for _, file := range idx.files {
		if file.IsBrokenSymlink || file.Size > 2*1024*1024 || !isMachinePathTarget(file.Path) {
			continue
		}
		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		if isBinaryContent(data) {
			continue
		}
		for i, rawLine := range strings.Split(string(data), "\n") {
			line := strings.TrimRight(rawLine, "\r")
			lineNum := i + 1
			matched := false

			for _, m := range macLinuxUserPathRE.FindAllStringSubmatch(line, -1) {
				if isPlaceholderUser(m[2]) {
					continue
				}
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Line:     lineNum,
					Rule:     "machine-path",
					Severity: sev,
					Message:  fmt.Sprintf("machine-specific user path found: %s", m[1]),
					Hint:     "Replace absolute user paths with repository-relative paths or placeholders like <user>.",
				})
				matched = true
				break
			}
			if matched {
				continue
			}

			for _, m := range windowsUserPathRE.FindAllStringSubmatch(line, -1) {
				if isPlaceholderUser(m[2]) {
					continue
				}
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Line:     lineNum,
					Rule:     "machine-path",
					Severity: sev,
					Message:  fmt.Sprintf("machine-specific Windows user path found: %s", m[1]),
					Hint:     "Replace absolute user paths with repository-relative paths.",
				})
				matched = true
				break
			}
			if matched {
				continue
			}

			for _, m := range worktreePathRE.FindAllStringSubmatch(line, -1) {
				if isPlaceholderUser(m[2]) {
					continue
				}
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Line:     lineNum,
					Rule:     "machine-path",
					Severity: sev,
					Message:  fmt.Sprintf("local worktree path found: %s", strings.TrimRight(m[1], ".,;:")),
					Hint:     "Replace worktree-specific paths with repository-relative paths.",
				})
				break
			}
		}
	}
	return findings, nil
}

type commandManifests struct {
	hasJust    bool
	justNames  map[string]bool
	hasPkg     bool
	pkgScripts map[string]bool
	hasMake    bool
	makeNames  map[string]bool
}

func readFirstExisting(ws contract.WorkspaceFS, names []string) ([]byte, bool) {
	for _, name := range names {
		if data, err := ws.ReadFile(name); err == nil {
			return data, true
		}
	}
	return nil, false
}

var yarnBuiltins = map[string]bool{
	"add": true, "bin": true, "cache": true, "config": true, "create": true,
	"dedupe": true, "dlx": true, "exec": true, "explain": true, "help": true,
	"info": true, "init": true, "install": true, "link": true, "node": true,
	"npm": true, "pack": true, "patch": true, "plugin": true, "publish": true,
	"rebuild": true, "remove": true, "run": true, "set": true, "stage": true,
	"unlink": true, "unplug": true, "up": true, "upgrade": true, "version": true,
	"why": true, "workspace": true, "workspaces": true,
}

func loadCommandManifests(ws contract.WorkspaceFS) (commandManifests, error) {
	var m commandManifests

	if data, ok := readFirstExisting(ws, []string{"justfile", "Justfile", ".justfile"}); ok {
		m.hasJust = true
		m.justNames = make(map[string]bool)
		for _, rawLine := range strings.Split(string(data), "\n") {
			line := strings.TrimRight(rawLine, "\r")
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.HasPrefix(trimmed, "alias ") {
				rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "alias "))
				if eq := strings.Index(rest, ":="); eq > 0 {
					m.justNames[strings.TrimSpace(rest[:eq])] = true
				}
				continue
			}
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				continue
			}
			if idx := strings.Index(line, ":="); idx >= 0 {
				if colon := strings.Index(line, ":"); colon == idx {
					continue
				}
			}
			if match := justRecipeHeadRE.FindStringSubmatch(line); match != nil {
				name := match[1]
				if name == "set" || name == "alias" || name == "export" || name == "import" || name == "mod" {
					continue
				}
				m.justNames[name] = true
			}
		}
	}

	if data, err := ws.ReadFile("package.json"); err == nil {
		var pkg struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(data, &pkg) == nil && pkg.Scripts != nil {
			m.hasPkg = true
			m.pkgScripts = make(map[string]bool, len(pkg.Scripts))
			for name := range pkg.Scripts {
				m.pkgScripts[name] = true
			}
		}
	}

	if data, ok := readFirstExisting(ws, []string{"Makefile", "makefile", "GNUmakefile"}); ok {
		m.hasMake = true
		m.makeNames = make(map[string]bool)
		for _, match := range makeTargetDefRE.FindAllStringSubmatch(string(data), -1) {
			if !strings.HasPrefix(match[1], ".") {
				m.makeNames[match[1]] = true
			}
		}
	}

	return m, nil
}

func checkStaleCommands(ws contract.WorkspaceFS, idx *repoIndex, sev contract.Severity) ([]contract.Finding, error) {
	manifests, err := loadCommandManifests(ws)
	if err != nil {
		return nil, err
	}
	if !manifests.hasJust && !manifests.hasPkg && !manifests.hasMake {
		return nil, nil
	}

	var findings []contract.Finding
	for _, file := range idx.files {
		if file.IsBrokenSymlink {
			continue
		}
		if file.Name != "AGENTS.md" && file.Path != "README.md" && file.Name != "SKILL.md" {
			continue
		}
		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		pm := parseMarkdown(string(data))
		seen := make(map[string]bool)

		checkText := func(line int, text string) {
			if manifests.hasJust {
				for _, match := range cmdJustRE.FindAllStringSubmatch(text, -1) {
					recipe := match[1]
					key := "just " + recipe
					if !manifests.justNames[recipe] && !seen[key] {
						seen[key] = true
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     line,
							Rule:     "stale-command",
							Severity: sev,
							Message:  fmt.Sprintf("command %q references missing justfile recipe %q", key, recipe),
							Hint:     "Update the documented command to match a recipe defined in justfile.",
						})
					}
				}
			}
			if manifests.hasPkg {
				for _, match := range cmdNpmRunRE.FindAllStringSubmatch(text, -1) {
					script := match[1]
					if strings.HasPrefix(script, "-") {
						continue
					}
					key := match[0]
					if !manifests.pkgScripts[script] && !seen[key] {
						seen[key] = true
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     line,
							Rule:     "stale-command",
							Severity: sev,
							Message:  fmt.Sprintf("command %q references missing package.json script %q", key, script),
							Hint:     "Update the documented command to match a script in package.json.",
						})
					}
				}
				for _, match := range cmdYarnScriptRE.FindAllStringSubmatch(text, -1) {
					script := match[1]
					if strings.HasPrefix(script, "-") || (!strings.Contains(match[0], " run ") && yarnBuiltins[script]) {
						continue
					}
					key := match[0]
					if !manifests.pkgScripts[script] && !seen[key] {
						seen[key] = true
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     line,
							Rule:     "stale-command",
							Severity: sev,
							Message:  fmt.Sprintf("command %q references missing package.json script %q", key, script),
							Hint:     "Update the documented command to match a script in package.json.",
						})
					}
				}
			}
			if manifests.hasMake {
				for _, match := range cmdMakeRE.FindAllStringSubmatch(text, -1) {
					target := match[1]
					if strings.HasPrefix(target, "-") {
						continue
					}
					key := "make " + target
					if !manifests.makeNames[target] && !seen[key] {
						seen[key] = true
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     line,
							Rule:     "stale-command",
							Severity: sev,
							Message:  fmt.Sprintf("command %q references missing Makefile target %q", key, target),
							Hint:     "Update the documented command to match a target defined in Makefile.",
						})
					}
				}
			}
		}

		for _, code := range pm.InlineCode {
			checkText(code.Line, code.Value)
		}
		for _, fence := range pm.Fences {
			switch fence.Lang {
			case "", "sh", "bash", "zsh", "shell", "console":
				for offset, l := range fence.Lines {
					if strings.HasPrefix(strings.TrimSpace(l), "#") {
						continue
					}
					checkText(fence.StartLine+1+offset, l)
				}
			}
		}
	}

	return findings, nil
}

func countLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	s := strings.TrimSuffix(string(data), "\n")
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func checkContextBudget(ws contract.WorkspaceFS, idx *repoIndex, cfg contextBudgetRuleConfig) ([]contract.Finding, error) {
	var findings []contract.Finding
	fileLines := make(map[string]int)
	fileIncludes := make(map[string][]string)

	for _, file := range idx.files {
		if file.IsBrokenSymlink || file.Name != "AGENTS.md" {
			continue
		}
		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		lines := countLines(data)
		fileLines[file.Path] = lines
		pm := parseMarkdown(string(data))
		for _, inc := range pm.Includes {
			if resolved, ok, err := resolveIncludeTarget(ws, file.Path, inc.Target); err == nil && ok {
				fileIncludes[file.Path] = append(fileIncludes[file.Path], resolved)
			}
		}
		if cfg.MaxLines > 0 && lines > cfg.MaxLines {
			findings = append(findings, contract.Finding{
				Path:     file.Path,
				Rule:     "agents-context-budget",
				Severity: cfg.Level,
				Message:  fmt.Sprintf("AGENTS.md has %d lines, exceeding maxLines (%d)", lines, cfg.MaxLines),
				Hint:     "Move detailed reference material to linked docs to keep AGENTS.md concise.",
			})
		}
	}

	if cfg.MaxChainLines <= 0 {
		return findings, nil
	}

	for _, file := range idx.files {
		if file.IsBrokenSymlink || file.Name != "AGENTS.md" {
			continue
		}
		visited := make(map[string]bool)
		total := 0

		var addWithIncludes func(rel string) error
		addWithIncludes = func(rel string) error {
			if visited[rel] {
				return nil
			}
			visited[rel] = true
			if n, ok := fileLines[rel]; ok {
				total += n
				for _, inc := range fileIncludes[rel] {
					if err := addWithIncludes(inc); err != nil {
						return err
					}
				}
				return nil
			}
			data, err := ws.ReadFile(rel)
			if err != nil {
				return nil
			}
			total += countLines(data)
			pm := parseMarkdown(string(data))
			for _, inc := range pm.Includes {
				if resolved, ok, err := resolveIncludeTarget(ws, rel, inc.Target); err == nil && ok {
					if err := addWithIncludes(resolved); err != nil {
						return err
					}
				}
			}
			return nil
		}

		dir := pathpkg.Dir(file.Path)
		ancestors := ancestorDirs(dir)
		for _, anc := range ancestors {
			cand := joinRel(anc, "AGENTS.md")
			if _, ok := fileLines[cand]; ok {
				if err := addWithIncludes(cand); err != nil {
					return nil, err
				}
			}
		}

		if total > cfg.MaxChainLines {
			findings = append(findings, contract.Finding{
				Path:     file.Path,
				Rule:     "agents-context-budget",
				Severity: cfg.Level,
				Message:  fmt.Sprintf("cumulative AGENTS.md chain has %d lines, exceeding maxChainLines (%d)", total, cfg.MaxChainLines),
				Hint:     "Trim inherited AGENTS.md files or extract deep documentation into on-demand links.",
			})
		}
	}

	return findings, nil
}

func ancestorDirs(dir string) []string {
	dir = cleanRelPath(dir)
	if dir == "." {
		return []string{"."}
	}
	parts := strings.Split(dir, "/")
	out := []string{"."}
	cur := ""
	for _, p := range parts {
		if cur == "" {
			cur = p
		} else {
			cur = cur + "/" + p
		}
		out = append(out, cur)
	}
	return out
}

func checkAgentTooling(ws contract.WorkspaceFS, idx *repoIndex, cfg agentToolingRuleConfig) ([]contract.Finding, error) {
	var findings []contract.Finding

	for _, file := range idx.files {
		if file.IsBrokenSymlink {
			continue
		}

		if file.Name == "SKILL.md" && strings.HasPrefix(file.Path, ".agents/skills/") {
			data, err := ws.ReadFile(file.Path)
			if err != nil {
				return nil, err
			}
			fm, ok := parseFrontmatter(string(data))
			folderName := pathpkg.Base(pathpkg.Dir(file.Path))
			if !ok {
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Rule:     "skill-invalid-frontmatter",
					Severity: cfg.Level,
					Message:  "SKILL.md is missing YAML frontmatter with name and description",
					Hint:     fmt.Sprintf("Add YAML frontmatter with `name: %s` and a concise `description`.", folderName),
				})
				continue
			}
			if fm["name"] != folderName {
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Rule:     "skill-invalid-frontmatter",
					Severity: cfg.Level,
					Message:  fmt.Sprintf("SKILL.md frontmatter name %q does not match directory name %q", fm["name"], folderName),
					Hint:     fmt.Sprintf("Set frontmatter `name: %s` to match the skill folder.", folderName),
				})
			}
			desc := strings.TrimSpace(fm["description"])
			if desc == "" {
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Rule:     "skill-invalid-frontmatter",
					Severity: cfg.Level,
					Message:  "SKILL.md frontmatter description is empty",
					Hint:     "Add a concise one-sentence description of when to use this skill.",
				})
			} else if cfg.MaxDescriptionChars > 0 && len([]rune(desc)) > cfg.MaxDescriptionChars {
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Rule:     "skill-invalid-frontmatter",
					Severity: cfg.Level,
					Message:  fmt.Sprintf("SKILL.md description is %d chars, exceeding maxDescriptionChars (%d)", len([]rune(desc)), cfg.MaxDescriptionChars),
					Hint:     "Shorten the skill description to avoid bloating system prompts.",
				})
			}
		}

		if file.Path == ".claude/settings.json" || file.Path == ".claude/settings.local.json" {
			data, err := ws.ReadFile(file.Path)
			if err != nil {
				return nil, err
			}
			hookFindings, err := checkClaudeHooks(ws, file.Path, data, cfg.Level)
			if err != nil {
				return nil, err
			}
			findings = append(findings, hookFindings...)
		}
	}

	return findings, nil
}

func parseFrontmatter(content string) (map[string]string, bool) {
	lines := strings.Split(content, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return nil, false
	}
	res := make(map[string]string)
	blockKey := ""
	var blockParts []string
	flushBlock := func() {
		if blockKey != "" {
			res[blockKey] = strings.TrimSpace(strings.Join(blockParts, " "))
			blockKey = ""
			blockParts = nil
		}
	}
	for i := 1; i < len(lines); i++ {
		raw := strings.TrimRight(lines[i], "\r")
		trimmed := strings.TrimSpace(raw)
		if trimmed == "---" {
			flushBlock()
			return res, true
		}
		if blockKey != "" {
			if len(raw) > 0 && (raw[0] == ' ' || raw[0] == '\t') {
				if trimmed != "" {
					blockParts = append(blockParts, trimmed)
				}
				continue
			}
			if trimmed == "" {
				continue
			}
			flushBlock()
		}
		if len(raw) > 0 && (raw[0] == ' ' || raw[0] == '\t') {
			continue
		}
		if colon := strings.Index(trimmed, ":"); colon > 0 {
			k := strings.TrimSpace(trimmed[:colon])
			v := strings.TrimSpace(trimmed[colon+1:])
			if v == ">" || v == "|" || v == ">-" || v == "|-" {
				blockKey = k
				blockParts = nil
				continue
			}
			v = strings.Trim(v, `"'`)
			res[k] = v
		}
	}
	return nil, false
}

func checkClaudeHooks(ws contract.WorkspaceFS, settingsPath string, data []byte, sev contract.Severity) ([]contract.Finding, error) {
	var raw struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return []contract.Finding{{
			Path:     settingsPath,
			Rule:     "hook-invalid-settings",
			Severity: sev,
			Message:  fmt.Sprintf("invalid JSON in %s: %v", settingsPath, err),
			Hint:     fmt.Sprintf("Fix the JSON syntax in %s.", settingsPath),
		}}, nil
	}

	var findings []contract.Finding
	for _, groups := range raw.Hooks {
		for _, group := range groups {
			for _, h := range group.Hooks {
				if h.Type != "command" {
					continue
				}
				fields := strings.Fields(strings.TrimSpace(h.Command))
				if len(fields) == 0 {
					continue
				}
				scriptArg := ""
				directExec := false
				first := fields[0]
				if strings.HasPrefix(first, "./") || strings.Contains(first, "/") {
					scriptArg = first
					directExec = true
				} else if (first == "sh" || first == "bash" || first == "node" || first == "python3") && len(fields) >= 2 {
					if strings.HasPrefix(fields[1], "./") || strings.Contains(fields[1], "/") {
						scriptArg = fields[1]
					}
				}
				scriptArg = strings.Trim(scriptArg, `"'`)
				scriptArg = strings.TrimPrefix(scriptArg, "$CLAUDE_PROJECT_DIR/")
				scriptArg = strings.TrimPrefix(scriptArg, "${CLAUDE_PROJECT_DIR}/")
				if scriptArg == "" || strings.HasPrefix(scriptArg, "/") || strings.Contains(scriptArg, "$") {
					continue
				}
				rel := cleanRelPath(scriptArg)
				entry, exists, err := ws.Stat(rel)
				if err != nil {
					return nil, err
				}
				if !exists || entry.IsDir {
					findings = append(findings, contract.Finding{
						Path:     settingsPath,
						Rule:     "hook-missing-script",
						Severity: sev,
						Message:  fmt.Sprintf("hook command script does not exist: %s", rel),
						Hint:     fmt.Sprintf("Create %s or update the hook command in %s.", rel, settingsPath),
					})
					continue
				}
				if directExec && !entry.Executable {
					findings = append(findings, contract.Finding{
						Path:     settingsPath,
						Rule:     "hook-not-executable",
						Severity: sev,
						Message:  fmt.Sprintf("hook script is not executable: %s", rel),
						Hint:     fmt.Sprintf("Run `chmod +x %s` so the hook can execute.", rel),
					})
				}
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
		if file.Size > 2*1024*1024 {
			continue
		}
		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		if isBinaryContent(data) {
			continue
		}
		for i, rawLine := range strings.Split(string(data), "\n") {
			line := strings.TrimRight(rawLine, "\r")
			if conflictStartRE.MatchString(line) || conflictEndRE.MatchString(line) {
				findings = append(findings, contract.Finding{
					Path:     file.Path,
					Line:     i + 1,
					Rule:     "merge-conflict-marker",
					Severity: sev,
					Message:  "unresolved Git merge conflict marker found",
					Hint:     "Resolve the merge conflict and remove all conflict markers.",
				})
				break
			}
		}
	}
	return findings, nil
}

func isBinaryContent(data []byte) bool {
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

func checkImportBoundaries(ws contract.WorkspaceFS, idx *repoIndex, rules []importBoundaryRule) ([]contract.Finding, error) {
	var findings []contract.Finding

	for _, file := range idx.files {
		if file.IsBrokenSymlink {
			continue
		}
		ext := strings.ToLower(pathpkg.Ext(file.Path))
		if ext != ".ts" && ext != ".tsx" && ext != ".js" && ext != ".jsx" && ext != ".mjs" && ext != ".cjs" && ext != ".go" && ext != ".py" {
			continue
		}

		var matching []importBoundaryRule
		for _, r := range rules {
			if r.Level == contract.SeverityOff {
				continue
			}
			if ok, err := matchGlob(r.From, file.Path); err == nil && ok {
				matching = append(matching, r)
			}
		}
		if len(matching) == 0 {
			continue
		}

		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		imports := extractImports(file.Path, ext, string(data))
		for _, imp := range imports {
			for _, r := range matching {
				for _, disallow := range r.Disallow {
					if matchesDisallowedImport(imp.resolved, imp.raw, disallow) {
						hint := r.Hint
						if hint == "" {
							hint = fmt.Sprintf("Remove disallowed import %q from %s.", imp.raw, file.Path)
						}
						findings = append(findings, contract.Finding{
							Path:     file.Path,
							Line:     imp.line,
							Rule:     "import-boundary",
							Severity: r.Level,
							Message:  fmt.Sprintf("disallowed import %q violates boundary %s -> %s", imp.raw, r.From, disallow),
							Hint:     hint,
						})
					}
				}
			}
		}
	}

	return findings, nil
}

type extractedImport struct {
	line     int
	raw      string
	resolved string
}

func extractImports(filePath, ext, content string) []extractedImport {
	var out []extractedImport
	lines := strings.Split(content, "\n")

	switch ext {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*") {
				continue
			}
			for _, m := range tsImportRE.FindAllStringSubmatch(line, -1) {
				raw := m[1]
				resolved := raw
				if strings.HasPrefix(raw, ".") {
					resolved = cleanRelPath(pathpkg.Join(pathpkg.Dir(filePath), raw))
				}
				out = append(out, extractedImport{line: i + 1, raw: raw, resolved: resolved})
			}
		}
	case ".go":
		inBlock := false
		for i, rawLine := range lines {
			trimmed := strings.TrimSpace(rawLine)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if strings.HasPrefix(trimmed, "import (") {
				inBlock = true
				continue
			}
			if inBlock {
				if trimmed == ")" {
					inBlock = false
					continue
				}
				if m := goImportLineRE.FindStringSubmatch(rawLine); m != nil {
					out = append(out, extractedImport{line: i + 1, raw: m[1], resolved: m[1]})
				}
				continue
			}
			if m := goSingleImpRE.FindStringSubmatch(rawLine); m != nil {
				out = append(out, extractedImport{line: i + 1, raw: m[1], resolved: m[1]})
			}
		}
	case ".py":
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if m := pyFromImportRE.FindStringSubmatch(line); m != nil {
				raw := m[1]
				out = append(out, extractedImport{line: i + 1, raw: raw, resolved: strings.ReplaceAll(raw, ".", "/")})
			} else if m := pyImportRE.FindStringSubmatch(line); m != nil {
				raw := m[1]
				out = append(out, extractedImport{line: i + 1, raw: raw, resolved: strings.ReplaceAll(raw, ".", "/")})
			}
		}
	}
	return out
}

func matchesDisallowedImport(resolved, raw, disallow string) bool {
	if ok, err := matchGlob(disallow, resolved); err == nil && ok {
		return true
	}
	if ok, err := matchGlob(disallow, raw); err == nil && ok {
		return true
	}
	if !strings.HasPrefix(disallow, "**/") {
		if ok, err := matchGlob("**/"+disallow, resolved); err == nil && ok {
			return true
		}
	}
	return false
}

func checkCustomRules(ws contract.WorkspaceFS, idx *repoIndex, rules []customRuleConfig) ([]contract.Finding, error) {
	var findings []contract.Finding

	for _, file := range idx.files {
		if file.IsBrokenSymlink || file.Size > 2*1024*1024 {
			continue
		}
		var active []customRuleConfig
		for _, r := range rules {
			if r.Level == contract.SeverityOff {
				continue
			}
			if len(r.Include) > 0 && !matchesAnyGlob(r.Include, file.Path) {
				continue
			}
			if matchesAnyGlob(r.Exclude, file.Path) {
				continue
			}
			active = append(active, r)
		}
		if len(active) == 0 {
			continue
		}
		data, err := ws.ReadFile(file.Path)
		if err != nil {
			return nil, err
		}
		if isBinaryContent(data) {
			continue
		}
		lines := strings.Split(string(data), "\n")
		for _, r := range active {
			for i, rawLine := range lines {
				line := strings.TrimRight(rawLine, "\r")
				if r.re.MatchString(line) {
					msg := r.Message
					if msg == "" {
						msg = fmt.Sprintf("matched forbidden pattern %q", r.Pattern)
					}
					findings = append(findings, contract.Finding{
						Path:     file.Path,
						Line:     i + 1,
						Rule:     r.ID,
						Severity: r.Level,
						Message:  msg,
						Hint:     r.Hint,
					})
				}
			}
		}
	}

	return findings, nil
}

func matchesAnyGlob(patterns []string, rel string) bool {
	for _, p := range patterns {
		if ok, err := matchGlob(p, rel); err == nil && ok {
			return true
		}
	}
	return false
}
