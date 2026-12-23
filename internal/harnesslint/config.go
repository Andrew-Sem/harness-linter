package harnesslint

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

const defaultConfigFileName = "harnesslint.json"

var defaultIgnorePatterns = []string{
	"**/.git/**",
	"**/node_modules/**",
	"**/dist/**",
	"**/vendor/**",
	"thoughts/**",
	"bin/**",
}

type ruleConfig struct {
	Level contract.Severity
}

type pairingRuleConfig struct {
	Level contract.Severity
	Shims []string
}

type nestedGuideRuleConfig struct {
	Level contract.Severity
	Mode  string
}

type contextBudgetRuleConfig struct {
	Level    contract.Severity
	MaxLines int
	MaxChars int
}

type config struct {
	ignorePatterns    []string
	useDefaultIgnores bool
	useGitignore      bool
	pairing           pairingRuleConfig
	claudeInclude     ruleConfig
	nestedGuide       nestedGuideRuleConfig
	contextBudget     contextBudgetRuleConfig
	brokenLinks       ruleConfig
	brokenAnchors     ruleConfig
	includeGraph      ruleConfig
	machinePaths      ruleConfig
	repoHygiene       ruleConfig
}

type rawConfig struct {
	Files  rawFilesConfig  `json:"files"`
	Linter rawLinterConfig `json:"linter"`
}

type rawFilesConfig struct {
	Ignore            []string `json:"ignore"`
	UseDefaultIgnores *bool    `json:"useDefaultIgnores"`
	UseGitignore      *bool    `json:"useGitignore"`
}

type rawLinterConfig struct {
	Rules rawRulesConfig `json:"rules"`
}

type rawRulesConfig struct {
	Pairing       json.RawMessage `json:"pairing"`
	ClaudeInclude json.RawMessage `json:"claudeInclude"`
	NestedGuide   json.RawMessage `json:"nestedGuide"`
	ContextBudget json.RawMessage `json:"contextBudget"`
	BrokenLinks   json.RawMessage `json:"brokenLinks"`
	BrokenAnchors json.RawMessage `json:"brokenAnchors"`
	IncludeGraph  json.RawMessage `json:"includeGraph"`
	MachinePaths  json.RawMessage `json:"machinePaths"`
	RepoHygiene   json.RawMessage `json:"repoHygiene"`
}

func defaultConfig() config {
	return config{
		ignorePatterns:    append([]string(nil), defaultIgnorePatterns...),
		useDefaultIgnores: true,
		useGitignore:      true,
		pairing:           pairingRuleConfig{Level: contract.SeverityError, Shims: []string{"CLAUDE.md"}},
		claudeInclude:     ruleConfig{Level: contract.SeverityError},
		nestedGuide:       nestedGuideRuleConfig{Level: contract.SeverityError, Mode: "conflict"},
		contextBudget:     contextBudgetRuleConfig{Level: contract.SeverityError, MaxLines: 100, MaxChars: 8000},
		brokenLinks:       ruleConfig{Level: contract.SeverityError},
		brokenAnchors:     ruleConfig{Level: contract.SeverityError},
		includeGraph:      ruleConfig{Level: contract.SeverityError},
		machinePaths:      ruleConfig{Level: contract.SeverityError},
		repoHygiene:       ruleConfig{Level: contract.SeverityError},
	}
}

func loadConfig(ws contract.WorkspaceFS, configPath string) (config, error) {
	cfg := defaultConfig()
	rel := defaultConfigFileName
	explicit := false
	if strings.TrimSpace(configPath) != "" {
		rel = cleanRelPath(strings.TrimSpace(configPath))
		explicit = true
	}

	entry, exists, err := ws.Stat(rel)
	if err != nil {
		return config{}, err
	}
	if !exists || entry.IsDir {
		if explicit {
			return config{}, fmt.Errorf("config file not found: %s", rel)
		}
		return cfg, nil
	}

	content, err := ws.ReadFile(rel)
	if err != nil {
		return config{}, err
	}

	var raw rawConfig
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return config{}, fmt.Errorf("parse %s: %w", rel, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return config{}, fmt.Errorf("parse %s: unexpected trailing content", rel)
	}

	if raw.Files.UseDefaultIgnores != nil {
		cfg.useDefaultIgnores = *raw.Files.UseDefaultIgnores
	}
	if raw.Files.UseGitignore != nil {
		cfg.useGitignore = *raw.Files.UseGitignore
	}
	if cfg.useDefaultIgnores {
		cfg.ignorePatterns = append([]string(nil), defaultIgnorePatterns...)
	} else {
		cfg.ignorePatterns = nil
	}
	for _, pat := range raw.Files.Ignore {
		if err := validateGlob(pat); err != nil {
			return config{}, err
		}
		cfg.ignorePatterns = append(cfg.ignorePatterns, pat)
	}

	if len(raw.Linter.Rules.Pairing) > 0 {
		if err := decodePairingRule(raw.Linter.Rules.Pairing, &cfg.pairing); err != nil {
			return config{}, fmt.Errorf("parse %s rules.pairing: %w", rel, err)
		}
	}
	if len(raw.Linter.Rules.ClaudeInclude) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.ClaudeInclude)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.claudeInclude: %w", rel, err)
		}
		cfg.claudeInclude.Level = lvl
	}
	if len(raw.Linter.Rules.NestedGuide) > 0 {
		if err := decodeNestedGuideRule(raw.Linter.Rules.NestedGuide, &cfg.nestedGuide); err != nil {
			return config{}, fmt.Errorf("parse %s rules.nestedGuide: %w", rel, err)
		}
	}
	if len(raw.Linter.Rules.ContextBudget) > 0 {
		if err := decodeContextBudgetRule(raw.Linter.Rules.ContextBudget, &cfg.contextBudget); err != nil {
			return config{}, fmt.Errorf("parse %s rules.contextBudget: %w", rel, err)
		}
	}
	if len(raw.Linter.Rules.BrokenLinks) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.BrokenLinks)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.brokenLinks: %w", rel, err)
		}
		cfg.brokenLinks.Level = lvl
		if len(raw.Linter.Rules.BrokenAnchors) == 0 {
			cfg.brokenAnchors.Level = lvl
		}
	}
	if len(raw.Linter.Rules.BrokenAnchors) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.BrokenAnchors)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.brokenAnchors: %w", rel, err)
		}
		cfg.brokenAnchors.Level = lvl
	}
	if len(raw.Linter.Rules.IncludeGraph) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.IncludeGraph)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.includeGraph: %w", rel, err)
		}
		cfg.includeGraph.Level = lvl
	}
	if len(raw.Linter.Rules.MachinePaths) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.MachinePaths)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.machinePaths: %w", rel, err)
		}
		cfg.machinePaths.Level = lvl
	}
	if len(raw.Linter.Rules.RepoHygiene) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.RepoHygiene)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.repoHygiene: %w", rel, err)
		}
		cfg.repoHygiene.Level = lvl
	}

	return cfg, nil
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func validateSeverity(s contract.Severity) error {
	switch s {
	case contract.SeverityOff, contract.SeverityWarn, contract.SeverityError:
		return nil
	default:
		return fmt.Errorf("invalid severity %q (expected off, warn, or error)", s)
	}
}

func decodeSimpleLevel(raw json.RawMessage) (contract.Severity, error) {
	if isJSONNull(raw) {
		return "", fmt.Errorf("null is not a valid rule value")
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		if b {
			return contract.SeverityError, nil
		}
		return contract.SeverityOff, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		sev := contract.Severity(strings.TrimSpace(s))
		if err := validateSeverity(sev); err != nil {
			return "", err
		}
		return sev, nil
	}
	var obj struct {
		Level contract.Severity `json:"level"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return "", err
	}
	if obj.Level == "" {
		obj.Level = contract.SeverityError
	}
	if err := validateSeverity(obj.Level); err != nil {
		return "", err
	}
	return obj.Level, nil
}

func validateShims(shims []string) error {
	seen := make(map[string]bool, len(shims))
	for _, s := range shims {
		if s == "" || strings.TrimSpace(s) != s || strings.ContainsAny(s, "/\\\x00") || s == "." || s == ".." || strings.EqualFold(s, "AGENTS.md") {
			return fmt.Errorf("invalid shim name %q: must be a plain sibling filename other than AGENTS.md", s)
		}
		lower := strings.ToLower(s)
		if seen[lower] {
			return fmt.Errorf("invalid shim name %q: duplicate shim", s)
		}
		seen[lower] = true
	}
	return nil
}

func decodePairingRule(raw json.RawMessage, out *pairingRuleConfig) error {
	if isJSONNull(raw) {
		return fmt.Errorf("null is not a valid rule value")
	}
	if lvl, err := decodeSimpleLevel(raw); err == nil {
		out.Level = lvl
		return nil
	}
	var obj struct {
		Level contract.Severity `json:"level"`
		Shims []string          `json:"shims"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return err
	}
	if obj.Level != "" {
		if err := validateSeverity(obj.Level); err != nil {
			return err
		}
		out.Level = obj.Level
	}
	if obj.Shims != nil {
		if len(obj.Shims) == 0 {
			return fmt.Errorf("shims must not be empty")
		}
		if err := validateShims(obj.Shims); err != nil {
			return err
		}
		out.Shims = obj.Shims
	}
	return nil
}

func decodeNestedGuideRule(raw json.RawMessage, out *nestedGuideRuleConfig) error {
	if isJSONNull(raw) {
		return fmt.Errorf("null is not a valid rule value")
	}
	if lvl, err := decodeSimpleLevel(raw); err == nil {
		out.Level = lvl
		return nil
	}
	var obj struct {
		Level contract.Severity `json:"level"`
		Mode  string            `json:"mode"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return err
	}
	if obj.Level != "" {
		if err := validateSeverity(obj.Level); err != nil {
			return err
		}
		out.Level = obj.Level
	}
	if obj.Mode != "" {
		if obj.Mode != "conflict" && obj.Mode != "forbid" {
			return fmt.Errorf("invalid mode %q (expected conflict or forbid)", obj.Mode)
		}
		out.Mode = obj.Mode
	}
	return nil
}

func decodeContextBudgetRule(raw json.RawMessage, out *contextBudgetRuleConfig) error {
	if isJSONNull(raw) {
		return fmt.Errorf("null is not a valid rule value")
	}
	if lvl, err := decodeSimpleLevel(raw); err == nil {
		out.Level = lvl
		return nil
	}
	var obj struct {
		Level    contract.Severity `json:"level"`
		MaxLines *int              `json:"maxLines"`
		MaxChars *int              `json:"maxChars"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return err
	}
	if obj.Level != "" {
		if err := validateSeverity(obj.Level); err != nil {
			return err
		}
		out.Level = obj.Level
	} else {
		out.Level = contract.SeverityError
	}
	if obj.MaxLines != nil {
		if *obj.MaxLines < 0 {
			return fmt.Errorf("maxLines must be >= 0")
		}
		out.MaxLines = *obj.MaxLines
	}
	if obj.MaxChars != nil {
		if *obj.MaxChars < 0 {
			return fmt.Errorf("maxChars must be >= 0")
		}
		out.MaxChars = *obj.MaxChars
	}
	return nil
}
