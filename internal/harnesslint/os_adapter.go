package harnesslint

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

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
	if strings.ContainsRune(rel, '\x00') {
		return "", fmt.Errorf("invalid NUL byte in path: %q", rel)
	}
	clean := cleanRelPath(rel)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path escapes workspace root: %s", rel)
	}
	if clean == "." {
		return o.root, nil
	}
	return filepath.Join(o.root, filepath.FromSlash(clean)), nil
}

func (o *OSWorkspaceFS) escapesRoot(full string) bool {
	cur := full
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			rel, relErr := filepath.Rel(o.root, resolved)
			if relErr != nil {
				return true
			}
			rel = filepath.ToSlash(rel)
			return rel == ".." || strings.HasPrefix(rel, "../")
		}
		if !os.IsNotExist(err) {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return true
		}
		cur = parent
	}
}

func isMissingPathError(err error) bool {
	return os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EINVAL)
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
		isRegular := linfo.Mode().IsRegular()
		isBroken := false
		escapes := false
		size := linfo.Size()
		if isSymlink {
			sinfo, statErr := os.Stat(full)
			if statErr != nil {
				if isMissingPathError(statErr) {
					isBroken = true
				}
			} else {
				isDir = sinfo.IsDir()
				isRegular = sinfo.Mode().IsRegular()
				size = sinfo.Size()
				escapes = o.escapesRoot(full)
			}
		}
		entries = append(entries, contract.Entry{
			Path:            entryRel,
			Name:            name,
			IsDir:           isDir,
			IsRegular:       isRegular,
			IsSymlink:       isSymlink,
			IsBrokenSymlink: isBroken,
			EscapesRoot:     escapes,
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
	info, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", rel)
	}
	return os.ReadFile(full)
}

func (o *OSWorkspaceFS) Open(rel string) (fs.File, error) {
	full, err := o.fullPath(rel)
	if err != nil {
		return nil, err
	}
	return os.Open(full)
}

func (o *OSWorkspaceFS) Stat(rel string) (contract.Entry, bool, error) {
	clean := cleanRelPath(rel)
	full, err := o.fullPath(clean)
	if err != nil {
		return contract.Entry{}, false, err
	}
	info, err := os.Stat(full)
	if err != nil {
		if isMissingPathError(err) {
			return contract.Entry{}, false, nil
		}
		return contract.Entry{}, false, err
	}
	linfo, _ := os.Lstat(full)
	isSymlink := linfo != nil && linfo.Mode()&os.ModeSymlink != 0
	escapes := o.escapesRoot(full)
	return contract.Entry{
		Path:        clean,
		Name:        pathpkg.Base(clean),
		IsDir:       info.IsDir(),
		IsRegular:   info.Mode().IsRegular(),
		IsSymlink:   isSymlink,
		EscapesRoot: escapes,
		Size:        info.Size(),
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
		if isMissingPathError(err) {
			return contract.Entry{}, false, nil
		}
		return contract.Entry{}, false, err
	}
	isSymlink := linfo.Mode()&os.ModeSymlink != 0
	isBroken := false
	isDir := linfo.IsDir()
	isRegular := linfo.Mode().IsRegular()
	escapes := false
	size := linfo.Size()
	if isSymlink {
		if sinfo, statErr := os.Stat(full); statErr != nil {
			if isMissingPathError(statErr) {
				isBroken = true
			}
		} else {
			isDir = sinfo.IsDir()
			isRegular = sinfo.Mode().IsRegular()
			size = sinfo.Size()
			escapes = o.escapesRoot(full)
		}
	}
	return contract.Entry{
		Path:            clean,
		Name:            pathpkg.Base(clean),
		IsDir:           isDir,
		IsRegular:       isRegular,
		IsSymlink:       isSymlink,
		IsBrokenSymlink: isBroken,
		EscapesRoot:     escapes,
		Size:            size,
	}, true, nil
}

func (o *OSWorkspaceFS) WriteFile(rel string, data []byte, perm fs.FileMode) error {
	full, err := o.fullPath(rel)
	if err != nil {
		return err
	}
	parent := filepath.Dir(full)
	if o.escapesRoot(parent) {
		return fmt.Errorf("refusing to write outside workspace root: %s", rel)
	}
	if linfo, err := os.Lstat(full); err == nil {
		if linfo.IsDir() {
			return errors.New("refusing to overwrite directory")
		}
		if linfo.Mode()&os.ModeSymlink != 0 {
			return errors.New("refusing to write through symlink")
		}
		return errors.New("refusing to overwrite existing file")
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	if o.escapesRoot(parent) {
		return fmt.Errorf("refusing to write outside workspace root: %s", rel)
	}
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
