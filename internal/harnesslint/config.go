package harnesslint

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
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
	Level         contract.Severity
	MaxLines      int
	MaxChainLines int
}

type agentToolingRuleConfig struct {
	Level               contract.Severity
	MaxDescriptionChars int
}

type protectedPathsRuleConfig struct {
	Level contract.Severity
	Paths []string
}

type importBoundaryRule struct {
	From     string            `json:"from"`
	Disallow []string          `json:"disallow"`
	Hint     string            `json:"hint"`
	Level    contract.Severity `json:"level"`
}

type customRuleConfig struct {
	ID      string            `json:"id"`
	Pattern string            `json:"pattern"`
	Include []string          `json:"include"`
	Exclude []string          `json:"exclude"`
	Message string            `json:"message"`
	Hint    string            `json:"hint"`
	Level   contract.Severity `json:"level"`
	re      *regexp.Regexp
}

type config struct {
	ignorePatterns      []string
	useDefaultIgnores   bool
	useGitignore        bool
	pairing             pairingRuleConfig
	claudeInclude       ruleConfig
	nestedGuide         nestedGuideRuleConfig
	brokenLinks         ruleConfig
	brokenAnchors       ruleConfig
	includeGraph        ruleConfig
	operationalDocPaths ruleConfig
	machinePaths        ruleConfig
	staleCommands       ruleConfig
	contextBudget       contextBudgetRuleConfig
	agentTooling        agentToolingRuleConfig
	repoHygiene         ruleConfig
	noWeakenedGuards    ruleConfig
	protectedPaths      protectedPathsRuleConfig
	importBoundaries    []importBoundaryRule
	customRules         []customRuleConfig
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
	Pairing             json.RawMessage      `json:"pairing"`
	ClaudeInclude       json.RawMessage      `json:"claudeInclude"`
	NestedGuide         json.RawMessage      `json:"nestedGuide"`
	BrokenLinks         json.RawMessage      `json:"brokenLinks"`
	BrokenAnchors       json.RawMessage      `json:"brokenAnchors"`
	IncludeGraph        json.RawMessage      `json:"includeGraph"`
	OperationalDocPaths json.RawMessage      `json:"operationalDocPaths"`
	MachinePaths        json.RawMessage      `json:"machinePaths"`
	StaleCommands       json.RawMessage      `json:"staleCommands"`
	ContextBudget       json.RawMessage      `json:"contextBudget"`
	AgentTooling        json.RawMessage      `json:"agentTooling"`
	RepoHygiene         json.RawMessage      `json:"repoHygiene"`
	NoWeakenedGuards    json.RawMessage      `json:"noWeakenedGuards"`
	ProtectedPaths      json.RawMessage      `json:"protectedPaths"`
	ImportBoundaries    []importBoundaryRule `json:"importBoundaries"`
	CustomRules         []customRuleConfig   `json:"customRules"`
}

func defaultConfig() config {
	return config{
		ignorePatterns:      append([]string(nil), defaultIgnorePatterns...),
		useDefaultIgnores:   true,
		useGitignore:        true,
		pairing:             pairingRuleConfig{Level: contract.SeverityError, Shims: []string{"CLAUDE.md"}},
		claudeInclude:       ruleConfig{Level: contract.SeverityError},
		nestedGuide:         nestedGuideRuleConfig{Level: contract.SeverityError, Mode: "conflict"},
		brokenLinks:         ruleConfig{Level: contract.SeverityError},
		brokenAnchors:       ruleConfig{Level: contract.SeverityError},
		includeGraph:        ruleConfig{Level: contract.SeverityError},
		operationalDocPaths: ruleConfig{Level: contract.SeverityOff},
		machinePaths:        ruleConfig{Level: contract.SeverityError},
		staleCommands:       ruleConfig{Level: contract.SeverityError},
		contextBudget:       contextBudgetRuleConfig{Level: contract.SeverityOff, MaxLines: 200, MaxChainLines: 400},
		agentTooling:        agentToolingRuleConfig{Level: contract.SeverityError, MaxDescriptionChars: 300},
		repoHygiene:         ruleConfig{Level: contract.SeverityError},
		noWeakenedGuards:    ruleConfig{Level: contract.SeverityError},
		protectedPaths:      protectedPathsRuleConfig{Level: contract.SeverityOff},
	}
}

func loadConfig(ws contract.WorkspaceFS, configPath string) (config, error) {
	cfg := defaultConfig()
	rel := defaultConfigFileName
	explicit := false
	if strings.TrimSpace(configPath) != "" {
		rel = cleanRelPath(configPath)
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
	if decoder.More() {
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
	if len(raw.Linter.Rules.OperationalDocPaths) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.OperationalDocPaths)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.operationalDocPaths: %w", rel, err)
		}
		cfg.operationalDocPaths.Level = lvl
	}
	if len(raw.Linter.Rules.MachinePaths) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.MachinePaths)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.machinePaths: %w", rel, err)
		}
		cfg.machinePaths.Level = lvl
	}
	if len(raw.Linter.Rules.StaleCommands) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.StaleCommands)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.staleCommands: %w", rel, err)
		}
		cfg.staleCommands.Level = lvl
	}
	if len(raw.Linter.Rules.ContextBudget) > 0 {
		if err := decodeContextBudgetRule(raw.Linter.Rules.ContextBudget, &cfg.contextBudget); err != nil {
			return config{}, fmt.Errorf("parse %s rules.contextBudget: %w", rel, err)
		}
	}
	if len(raw.Linter.Rules.AgentTooling) > 0 {
		if err := decodeAgentToolingRule(raw.Linter.Rules.AgentTooling, &cfg.agentTooling); err != nil {
			return config{}, fmt.Errorf("parse %s rules.agentTooling: %w", rel, err)
		}
	}
	if len(raw.Linter.Rules.RepoHygiene) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.RepoHygiene)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.repoHygiene: %w", rel, err)
		}
		cfg.repoHygiene.Level = lvl
	}
	if len(raw.Linter.Rules.NoWeakenedGuards) > 0 {
		lvl, err := decodeSimpleLevel(raw.Linter.Rules.NoWeakenedGuards)
		if err != nil {
			return config{}, fmt.Errorf("parse %s rules.noWeakenedGuards: %w", rel, err)
		}
		cfg.noWeakenedGuards.Level = lvl
	}
	if len(raw.Linter.Rules.ProtectedPaths) > 0 {
		if err := decodeProtectedPathsRule(raw.Linter.Rules.ProtectedPaths, &cfg.protectedPaths); err != nil {
			return config{}, fmt.Errorf("parse %s rules.protectedPaths: %w", rel, err)
		}
	}

	for _, b := range raw.Linter.Rules.ImportBoundaries {
		if b.Level == "" {
			b.Level = contract.SeverityError
		}
		if err := validateSeverity(b.Level); err != nil {
			return config{}, err
		}
		if err := validateGlob(b.From); err != nil {
			return config{}, err
		}
		for _, d := range b.Disallow {
			if err := validateGlob(d); err != nil {
				return config{}, err
			}
		}
		cfg.importBoundaries = append(cfg.importBoundaries, b)
	}

	for _, cr := range raw.Linter.Rules.CustomRules {
		if strings.TrimSpace(cr.ID) == "" {
			return config{}, fmt.Errorf("custom rule missing id")
		}
		if cr.Level == "" {
			cr.Level = contract.SeverityError
		}
		if err := validateSeverity(cr.Level); err != nil {
			return config{}, err
		}
		re, err := regexp.Compile(cr.Pattern)
		if err != nil {
			return config{}, fmt.Errorf("invalid custom rule regex %q: %w", cr.ID, err)
		}
		cr.re = re
		for _, inc := range cr.Include {
			if err := validateGlob(inc); err != nil {
				return config{}, err
			}
		}
		for _, exc := range cr.Exclude {
			if err := validateGlob(exc); err != nil {
				return config{}, err
			}
		}
		cfg.customRules = append(cfg.customRules, cr)
	}

	return cfg, nil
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

func decodePairingRule(raw json.RawMessage, out *pairingRuleConfig) error {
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
	if len(obj.Shims) > 0 {
		out.Shims = obj.Shims
	}
	return nil
}

func decodeNestedGuideRule(raw json.RawMessage, out *nestedGuideRuleConfig) error {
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
	if lvl, err := decodeSimpleLevel(raw); err == nil {
		out.Level = lvl
		return nil
	}
	var obj struct {
		Level         contract.Severity `json:"level"`
		MaxLines      int               `json:"maxLines"`
		MaxChainLines int               `json:"maxChainLines"`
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
	if obj.MaxLines > 0 {
		out.MaxLines = obj.MaxLines
	}
	if obj.MaxChainLines > 0 {
		out.MaxChainLines = obj.MaxChainLines
	}
	return nil
}

func decodeAgentToolingRule(raw json.RawMessage, out *agentToolingRuleConfig) error {
	if lvl, err := decodeSimpleLevel(raw); err == nil {
		out.Level = lvl
		return nil
	}
	var obj struct {
		Level               contract.Severity `json:"level"`
		MaxDescriptionChars int               `json:"maxDescriptionChars"`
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
	if obj.MaxDescriptionChars > 0 {
		out.MaxDescriptionChars = obj.MaxDescriptionChars
	}
	return nil
}

func decodeProtectedPathsRule(raw json.RawMessage, out *protectedPathsRuleConfig) error {
	var paths []string
	if err := json.Unmarshal(raw, &paths); err == nil {
		for _, p := range paths {
			if err := validateGlob(p); err != nil {
				return err
			}
		}
		out.Level = contract.SeverityError
		out.Paths = paths
		return nil
	}
	var obj struct {
		Level contract.Severity `json:"level"`
		Paths []string          `json:"paths"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&obj); err != nil {
		return err
	}
	if obj.Level == "" {
		obj.Level = contract.SeverityError
	}
	if err := validateSeverity(obj.Level); err != nil {
		return err
	}
	for _, p := range obj.Paths {
		if err := validateGlob(p); err != nil {
			return err
		}
	}
	out.Level = obj.Level
	out.Paths = obj.Paths
	return nil
}
