package harnesslint

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

type OSWorkspaceFS struct {
	root string
}

func NewOSWorkspaceFS(root string) (*OSWorkspaceFS, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("root path is not a directory: %s", root)
	}
	return &OSWorkspaceFS{root: resolved}, nil
}

func (o *OSWorkspaceFS) Root() string {
	return o.root
}

func (o *OSWorkspaceFS) fullPath(rel string) (string, error) {
	clean := cleanRelPath(rel)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path escapes workspace root: %s", rel)
	}
	if clean == "." {
		return o.root, nil
	}
	return filepath.Join(o.root, filepath.FromSlash(clean)), nil
}

func (o *OSWorkspaceFS) ReadDir(rel string) ([]contract.Entry, error) {
	dirRel := cleanRelPath(rel)
	dirPath, err := o.fullPath(dirRel)
	if err != nil {
		return nil, err
	}
	dirEntries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}

	entries := make([]contract.Entry, 0, len(dirEntries))
	for _, d := range dirEntries {
		name := d.Name()
		entryRel := name
		if dirRel != "." {
			entryRel = dirRel + "/" + name
		}
		full := filepath.Join(dirPath, name)
		linfo, err := os.Lstat(full)
		if err != nil {
			continue
		}
		isSymlink := linfo.Mode()&os.ModeSymlink != 0
		isDir := linfo.IsDir()
		isBroken := false
		execBit := linfo.Mode()&0o111 != 0
		size := linfo.Size()
		if isSymlink {
			sinfo, statErr := os.Stat(full)
			if statErr != nil {
				isBroken = true
			} else {
				isDir = sinfo.IsDir()
				execBit = sinfo.Mode()&0o111 != 0
				size = sinfo.Size()
			}
		}
		entries = append(entries, contract.Entry{
			Path:            entryRel,
			Name:            name,
			IsDir:           isDir,
			IsSymlink:       isSymlink,
			IsBrokenSymlink: isBroken,
			Executable:      execBit,
			Size:            size,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

func (o *OSWorkspaceFS) ReadFile(rel string) ([]byte, error) {
	full, err := o.fullPath(rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

func (o *OSWorkspaceFS) Stat(rel string) (contract.Entry, bool, error) {
	clean := cleanRelPath(rel)
	full, err := o.fullPath(clean)
	if err != nil {
		return contract.Entry{}, false, err
	}
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return contract.Entry{}, false, nil
		}
		return contract.Entry{}, false, err
	}
	linfo, _ := os.Lstat(full)
	isSymlink := linfo != nil && linfo.Mode()&os.ModeSymlink != 0
	return contract.Entry{
		Path:       clean,
		Name:       pathpkg.Base(clean),
		IsDir:      info.IsDir(),
		IsSymlink:  isSymlink,
		Executable: info.Mode()&0o111 != 0,
		Size:       info.Size(),
	}, true, nil
}

func (o *OSWorkspaceFS) Lstat(rel string) (contract.Entry, bool, error) {
	clean := cleanRelPath(rel)
	full, err := o.fullPath(clean)
	if err != nil {
		return contract.Entry{}, false, err
	}
	linfo, err := os.Lstat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return contract.Entry{}, false, nil
		}
		return contract.Entry{}, false, err
	}
	isSymlink := linfo.Mode()&os.ModeSymlink != 0
	isBroken := false
	isDir := linfo.IsDir()
	execBit := linfo.Mode()&0o111 != 0
	size := linfo.Size()
	if isSymlink {
		if sinfo, statErr := os.Stat(full); statErr != nil {
			isBroken = true
		} else {
			isDir = sinfo.IsDir()
			execBit = sinfo.Mode()&0o111 != 0
			size = sinfo.Size()
		}
	}
	return contract.Entry{
		Path:            clean,
		Name:            pathpkg.Base(clean),
		IsDir:           isDir,
		IsSymlink:       isSymlink,
		IsBrokenSymlink: isBroken,
		Executable:      execBit,
		Size:            size,
	}, true, nil
}

func (o *OSWorkspaceFS) WriteFile(rel string, data []byte, perm fs.FileMode) error {
	full, err := o.fullPath(rel)
	if err != nil {
		return err
	}
	if linfo, err := os.Lstat(full); err == nil {
		if linfo.IsDir() {
			return errors.New("refusing to overwrite directory")
		}
		if linfo.Mode()&os.ModeSymlink != 0 {
			return errors.New("refusing to write through symlink")
		}
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, data, perm)
}

type OSGit struct {
	root string
}

func NewOSGit(root string) *OSGit {
	return &OSGit{root: root}
}

var hunkHeaderRE = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

func (g *OSGit) Diff(base string, staged bool) ([]contract.DiffFile, error) {
	args := []string{"-c", "core.quotepath=false", "diff", "--relative", "--unified=0", "--no-color"}
	switch {
	case staged:
		args = append(args, "--cached")
	case strings.TrimSpace(base) != "":
		args = append(args, base+"...HEAD")
	default:
		args = append(args, "HEAD")
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = g.root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git diff failed: %s", msg)
	}
	return parseUnifiedDiff(stdout.String()), nil
}

func parseUnifiedDiff(raw string) []contract.DiffFile {
	var files []contract.DiffFile
	var current *contract.DiffFile
	nextLine := 0

	flush := func() {
		if current != nil {
			files = append(files, *current)
			current = nil
		}
	}

	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			current = &contract.DiffFile{Status: "M"}
			if idx := strings.LastIndex(line, " b/"); idx >= 0 {
				current.Path = cleanRelPath(strings.Trim(line[idx+3:], `"`))
			}
			continue
		}
		if current == nil {
			continue
		}
		if strings.HasPrefix(line, "+++ b/") {
			current.Path = cleanRelPath(strings.Trim(strings.TrimPrefix(line, "+++ b/"), `"`))
			continue
		}
		if strings.HasPrefix(line, "--- a/") && current.Status == "D" {
			current.Path = cleanRelPath(strings.Trim(strings.TrimPrefix(line, "--- a/"), `"`))
			continue
		}
		if strings.HasPrefix(line, "new file mode ") {
			current.Status = "A"
			continue
		}
		if strings.HasPrefix(line, "deleted file mode ") {
			current.Status = "D"
			continue
		}
		if strings.HasPrefix(line, "rename to ") {
			current.Status = "R"
			current.Path = cleanRelPath(strings.TrimPrefix(line, "rename to "))
			continue
		}
		if m := hunkHeaderRE.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			nextLine = n
			continue
		}
		if strings.HasPrefix(line, "+++ ") || strings.HasPrefix(line, "--- ") {
			continue
		}
		if strings.HasPrefix(line, "+") && nextLine > 0 {
			current.AddedLines = append(current.AddedLines, contract.DiffLine{
				Line: nextLine,
				Text: line[1:],
			})
			nextLine++
		}
	}
	flush()
	return files
}
