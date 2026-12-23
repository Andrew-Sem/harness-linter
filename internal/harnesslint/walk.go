package harnesslint

import (
	pathpkg "path"
	"sort"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

type repoIndex struct {
	dirs     map[string][]contract.Entry
	dirList  []string
	files    []contract.Entry
	fileSet  map[string]contract.Entry
	allDirs  map[string]bool
	gitRules []gitignoreRule
	cfg      config
}

func buildRepoIndex(ws contract.WorkspaceFS, cfg config) (*repoIndex, error) {
	idx := &repoIndex{
		dirs:    make(map[string][]contract.Entry),
		fileSet: make(map[string]contract.Entry),
		allDirs: map[string]bool{".": true},
		cfg:     cfg,
	}

	if err := idx.walkDir(ws, ".", nil, false); err != nil {
		return nil, err
	}

	sort.Strings(idx.dirList)
	sort.Slice(idx.files, func(i, j int) bool {
		return idx.files[i].Path < idx.files[j].Path
	})
	return idx, nil
}

func (idx *repoIndex) walkDir(ws contract.WorkspaceFS, dirRel string, inheritedGitignore []gitignoreRule, parentGitIgnored bool) error {
	entries, err := ws.ReadDir(dirRel)
	if err != nil {
		return err
	}

	activeGitignore := inheritedGitignore
	if idx.cfg.useGitignore {
		for _, e := range entries {
			if !e.IsDir && !e.IsBrokenSymlink && e.IsRegular && e.Name == ".gitignore" {
				if data, readErr := ws.ReadFile(e.Path); readErr == nil {
					local := parseGitignore(dirRel, data)
					activeGitignore = append(append([]gitignoreRule(nil), inheritedGitignore...), local...)
					idx.gitRules = append(idx.gitRules, local...)
				}
				break
			}
		}
	}

	kept := make([]contract.Entry, 0, len(entries))
	for _, e := range entries {
		if idx.isConfigIgnored(e.Path, e.IsDir) {
			continue
		}
		if idx.isGitIgnoredEntry(e.Path, e.IsDir, activeGitignore, parentGitIgnored) {
			if e.IsDir && !e.IsSymlink && hasPossibleNegationForDir(activeGitignore, e.Path) {
				if err := idx.walkDir(ws, e.Path, activeGitignore, true); err != nil {
					return err
				}
			}
			continue
		}

		kept = append(kept, e)
		if e.IsDir && !e.IsSymlink {
			if err := idx.walkDir(ws, e.Path, activeGitignore, false); err != nil {
				return err
			}
		} else if !e.IsDir {
			idx.files = append(idx.files, e)
			idx.fileSet[e.Path] = e
		}
	}

	if !parentGitIgnored || len(kept) > 0 {
		idx.dirList = append(idx.dirList, dirRel)
		idx.allDirs[dirRel] = true
		idx.dirs[dirRel] = kept
	}
	return nil
}

func hasPossibleNegationForDir(rules []gitignoreRule, dirRel string) bool {
	dirRel = cleanRelPath(dirRel)
	for _, r := range rules {
		if !r.negated {
			continue
		}
		if r.baseDir != "." && dirRel != r.baseDir && !strings.HasPrefix(dirRel, r.baseDir+"/") {
			continue
		}
		if !r.anchored {
			return true
		}
		localDir := dirRel
		if r.baseDir != "." {
			localDir = strings.TrimPrefix(dirRel, r.baseDir+"/")
		}
		if strings.Contains(r.pattern, "**") {
			return true
		}
		patSegs := strings.Split(r.pattern, "/")
		dirSegs := strings.Split(localDir, "/")
		minLen := len(dirSegs)
		if len(patSegs) < minLen {
			minLen = len(patSegs)
		}
		prefixMatch := true
		for i := 0; i < minLen; i++ {
			ok, err := pathpkg.Match(patSegs[i], dirSegs[i])
			if err != nil || !ok {
				prefixMatch = false
				break
			}
		}
		if prefixMatch {
			return true
		}
	}
	return false
}

func (idx *repoIndex) isConfigIgnored(rel string, isDir bool) bool {
	rel = cleanRelPath(rel)
	if rel == "." || rel == "" {
		return false
	}
	for _, pat := range idx.cfg.ignorePatterns {
		if ok, err := matchGlob(pat, rel, isDir); err == nil && ok {
			return true
		}
	}
	return false
}

func (idx *repoIndex) isGitIgnoredEntry(rel string, isDir bool, rules []gitignoreRule, parentIgnored bool) bool {
	if !idx.cfg.useGitignore {
		return false
	}
	rel = cleanRelPath(rel)
	if rel == "." || rel == "" {
		return false
	}
	ignored := parentIgnored
	for _, r := range rules {
		if r.matchesSelf(rel, isDir) {
			ignored = !r.negated
		}
	}
	return ignored
}

func (idx *repoIndex) isGitIgnoredPath(rel string, isDir bool, rules []gitignoreRule) bool {
	if !idx.cfg.useGitignore {
		return false
	}
	rel = cleanRelPath(rel)
	if rel == "." || rel == "" {
		return false
	}
	segs := strings.Split(rel, "/")
	ignored := false
	prefix := ""
	for i := 0; i < len(segs); i++ {
		if i == 0 {
			prefix = segs[0]
		} else {
			prefix += "/" + segs[i]
		}
		segIsDir := isDir || i < len(segs)-1
		for _, r := range rules {
			if r.matchesSelf(prefix, segIsDir) {
				ignored = !r.negated
			}
		}
	}
	return ignored
}

func (idx *repoIndex) isIgnored(rel string, isDir bool) bool {
	if idx.isConfigIgnored(rel, isDir) {
		return true
	}
	return idx.isGitIgnoredPath(rel, isDir, idx.gitRules)
}
