package harnesslint

import (
	"fmt"
	pathpkg "path"
	"strings"
)

func normalizeGlobPattern(pattern string) (string, bool) {
	pattern = strings.TrimSpace(pattern)
	pattern = strings.ReplaceAll(pattern, "\\", "/")
	pattern = strings.TrimPrefix(pattern, "./")
	pattern = strings.TrimPrefix(pattern, "/")
	trailingSlash := strings.HasSuffix(pattern, "/")
	pattern = strings.TrimSuffix(pattern, "/")
	return pattern, trailingSlash
}

func validateGlob(pattern string) error {
	clean, _ := normalizeGlobPattern(pattern)
	if clean == "" {
		return nil
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == "**" {
			continue
		}
		if _, err := pathpkg.Match(seg, "a"); err != nil {
			return fmt.Errorf("invalid ignore pattern %q: %w", pattern, err)
		}
	}
	return nil
}

func matchGlob(pattern, rel string, isDir bool) (bool, error) {
	clean, trailingSlash := normalizeGlobPattern(pattern)
	if clean == "" {
		return false, nil
	}
	rel = cleanRelPath(rel)
	if rel == "." || rel == "" {
		return false, nil
	}

	if trailingSlash {
		patSegs := strings.Split(clean, "/")
		relSegs := strings.Split(rel, "/")
		if isDir {
			return matchSegments(patSegs, relSegs, true)
		}
		if len(relSegs) <= 1 {
			return false, nil
		}
		return matchSegments(patSegs, relSegs[:len(relSegs)-1], true)
	}

	if !strings.ContainsAny(clean, "*?[") {
		return rel == clean || strings.HasPrefix(rel, clean+"/"), nil
	}

	patSegs := strings.Split(clean, "/")
	relSegs := strings.Split(rel, "/")
	return matchSegments(patSegs, relSegs, false)
}

func matchSegments(patSegs, relSegs []string, matchDescendants bool) (bool, error) {
	memo := make(map[[2]int]bool)
	var dfs func(pi, ri int) (bool, error)
	dfs = func(pi, ri int) (bool, error) {
		key := [2]int{pi, ri}
		if res, ok := memo[key]; ok {
			return res, nil
		}
		if pi == len(patSegs) {
			if matchDescendants {
				memo[key] = true
				return true, nil
			}
			ok := ri == len(relSegs)
			memo[key] = ok
			return ok, nil
		}
		if patSegs[pi] == "**" {
			ok, err := dfs(pi+1, ri)
			if err != nil || ok {
				memo[key] = ok
				return ok, err
			}
			if ri < len(relSegs) {
				ok, err = dfs(pi, ri+1)
				memo[key] = ok
				return ok, err
			}
			memo[key] = false
			return false, nil
		}
		if ri == len(relSegs) {
			memo[key] = false
			return false, nil
		}
		segMatch, err := pathpkg.Match(patSegs[pi], relSegs[ri])
		if err != nil {
			return false, err
		}
		if !segMatch {
			memo[key] = false
			return false, nil
		}
		ok, err := dfs(pi+1, ri+1)
		memo[key] = ok
		return ok, err
	}
	return dfs(0, 0)
}

type gitignoreRule struct {
	baseDir  string
	pattern  string
	negated  bool
	dirOnly  bool
	anchored bool
}

func parseGitignore(baseDir string, data []byte) []gitignoreRule {
	var rules []gitignoreRule
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		negated := false
		if strings.HasPrefix(trimmed, "!") {
			negated = true
			trimmed = trimmed[1:]
		}
		if trimmed == "" {
			continue
		}
		dirOnly := strings.HasSuffix(trimmed, "/")
		trimmed = strings.TrimSuffix(trimmed, "/")
		anchored := strings.HasPrefix(trimmed, "/") || strings.Contains(trimmed, "/")
		trimmed = strings.TrimPrefix(trimmed, "/")
		if trimmed == "" {
			continue
		}
		rules = append(rules, gitignoreRule{
			baseDir:  cleanRelPath(baseDir),
			pattern:  trimmed,
			negated:  negated,
			dirOnly:  dirOnly,
			anchored: anchored,
		})
	}
	return rules
}

func (r gitignoreRule) matchesSelf(rel string, isDir bool) bool {
	rel = cleanRelPath(rel)
	var localRel string
	if r.baseDir == "." {
		localRel = rel
	} else {
		prefix := r.baseDir + "/"
		if !strings.HasPrefix(rel, prefix) {
			return false
		}
		localRel = strings.TrimPrefix(rel, prefix)
	}
	if localRel == "" || localRel == "." {
		return false
	}

	if r.dirOnly && !isDir {
		return false
	}

	if r.anchored {
		patSegs := strings.Split(r.pattern, "/")
		relSegs := strings.Split(localRel, "/")
		if len(patSegs) >= 2 && patSegs[len(patSegs)-1] == "**" {
			if len(relSegs) <= 1 {
				return false
			}
			ok, err := matchSegments(patSegs[:len(patSegs)-1], relSegs[:len(relSegs)-1], true)
			return err == nil && ok
		}
		ok, err := matchSegments(patSegs, relSegs, false)
		return err == nil && ok
	}

	base := pathpkg.Base(localRel)
	ok, err := pathpkg.Match(r.pattern, base)
	return err == nil && ok
}

func cleanRelPath(rel string) string {
	rel = strings.ReplaceAll(rel, "\\", "/")
	rel = pathpkg.Clean(rel)
	rel = strings.TrimPrefix(rel, "./")
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || rel == "." {
		return "."
	}
	return rel
}
