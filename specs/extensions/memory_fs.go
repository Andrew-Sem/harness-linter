package extensions

import (
	"errors"
	"io/fs"
	pathpkg "path"
	"sort"
	"strings"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

type memNode struct {
	isDir           bool
	isSymlink       bool
	isBrokenSymlink bool
	executable      bool
	data            []byte
}

type MemoryFS struct {
	nodes  map[string]*memNode
	writes map[string][]byte
}

func NewMemoryFS() *MemoryFS {
	return &MemoryFS{
		nodes: map[string]*memNode{
			".": {isDir: true},
		},
		writes: map[string][]byte{},
	}
}

func cleanRel(rel string) string {
	rel = strings.TrimSpace(rel)
	rel = strings.ReplaceAll(rel, "\\", "/")
	rel = pathpkg.Clean(rel)
	rel = strings.TrimPrefix(rel, "./")
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || rel == "." {
		return "."
	}
	return rel
}

func (m *MemoryFS) ensureParentDirs(rel string) {
	dir := pathpkg.Dir(rel)
	if dir == "." || dir == "" {
		return
	}
	parts := strings.Split(dir, "/")
	cur := ""
	for _, part := range parts {
		if cur == "" {
			cur = part
		} else {
			cur = cur + "/" + part
		}
		if _, ok := m.nodes[cur]; !ok {
			m.nodes[cur] = &memNode{isDir: true}
		}
	}
}

func (m *MemoryFS) SetFile(rel, content string) {
	rel = cleanRel(rel)
	m.ensureParentDirs(rel)
	m.nodes[rel] = &memNode{data: []byte(content)}
}

func (m *MemoryFS) SetExecutableFile(rel, content string) {
	rel = cleanRel(rel)
	m.ensureParentDirs(rel)
	m.nodes[rel] = &memNode{data: []byte(content), executable: true}
}

func (m *MemoryFS) SetDir(rel string) {
	rel = cleanRel(rel)
	m.ensureParentDirs(rel)
	m.nodes[rel] = &memNode{isDir: true}
}

func (m *MemoryFS) SetBrokenSymlink(rel string) {
	rel = cleanRel(rel)
	m.ensureParentDirs(rel)
	m.nodes[rel] = &memNode{isSymlink: true, isBrokenSymlink: true}
}

func (m *MemoryFS) Writes() map[string]string {
	out := make(map[string]string, len(m.writes))
	for k, v := range m.writes {
		out[k] = string(v)
	}
	return out
}

func (m *MemoryFS) ReadDir(rel string) ([]contract.Entry, error) {
	dir := cleanRel(rel)
	node, ok := m.nodes[dir]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if !node.isDir {
		return nil, errors.New("not a directory")
	}

	var entries []contract.Entry
	for p, n := range m.nodes {
		if p == "." || p == dir {
			continue
		}
		if pathpkg.Dir(p) != dir {
			continue
		}
		entries = append(entries, contract.Entry{
			Path:            p,
			Name:            pathpkg.Base(p),
			IsDir:           n.isDir,
			IsSymlink:       n.isSymlink,
			IsBrokenSymlink: n.isBrokenSymlink,
			Executable:      n.executable,
			Size:            int64(len(n.data)),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

func (m *MemoryFS) ReadFile(rel string) ([]byte, error) {
	p := cleanRel(rel)
	n, ok := m.nodes[p]
	if !ok || n.isBrokenSymlink {
		return nil, fs.ErrNotExist
	}
	if n.isDir {
		return nil, errors.New("is a directory")
	}
	cp := make([]byte, len(n.data))
	copy(cp, n.data)
	return cp, nil
}

func (m *MemoryFS) Stat(rel string) (contract.Entry, bool, error) {
	p := cleanRel(rel)
	n, ok := m.nodes[p]
	if !ok || n.isBrokenSymlink {
		return contract.Entry{}, false, nil
	}
	return contract.Entry{
		Path:            p,
		Name:            pathpkg.Base(p),
		IsDir:           n.isDir,
		IsSymlink:       n.isSymlink,
		IsBrokenSymlink: false,
		Executable:      n.executable,
		Size:            int64(len(n.data)),
	}, true, nil
}

func (m *MemoryFS) Lstat(rel string) (contract.Entry, bool, error) {
	p := cleanRel(rel)
	n, ok := m.nodes[p]
	if !ok {
		return contract.Entry{}, false, nil
	}
	return contract.Entry{
		Path:            p,
		Name:            pathpkg.Base(p),
		IsDir:           n.isDir,
		IsSymlink:       n.isSymlink,
		IsBrokenSymlink: n.isBrokenSymlink,
		Executable:      n.executable,
		Size:            int64(len(n.data)),
	}, true, nil
}

func (m *MemoryFS) WriteFile(rel string, data []byte, perm fs.FileMode) error {
	p := cleanRel(rel)
	if existing, ok := m.nodes[p]; ok {
		if existing.isDir {
			return errors.New("is a directory")
		}
		if existing.isSymlink {
			return errors.New("refusing to write through symlink")
		}
	}
	m.ensureParentDirs(p)
	cp := make([]byte, len(data))
	copy(cp, data)
	m.nodes[p] = &memNode{
		data:       cp,
		executable: perm&0o111 != 0,
	}
	m.writes[p] = cp
	return nil
}
