package extensions

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	pathpkg "path"
	"sort"
	"strings"
	"time"

	"github.com/Andrew-Sem/harness-linter/specs/contract"
)

type memNode struct {
	isDir           bool
	isRegular       bool
	isSymlink       bool
	isBrokenSymlink bool
	escapesRoot     bool
	unreadable      bool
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
	m.SetBytes(rel, []byte(content))
}

func (m *MemoryFS) SetBytes(rel string, data []byte) {
	rel = cleanRel(rel)
	m.ensureParentDirs(rel)
	cp := make([]byte, len(data))
	copy(cp, data)
	m.nodes[rel] = &memNode{isRegular: true, data: cp}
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

func (m *MemoryFS) SetEscapingSymlink(rel, content string) {
	rel = cleanRel(rel)
	m.ensureParentDirs(rel)
	m.nodes[rel] = &memNode{isRegular: true, isSymlink: true, escapesRoot: true, data: []byte(content)}
}

func (m *MemoryFS) SetSpecialFile(rel string) {
	rel = cleanRel(rel)
	m.ensureParentDirs(rel)
	m.nodes[rel] = &memNode{isRegular: false}
}

func (m *MemoryFS) SetUnreadableFile(rel string) {
	rel = cleanRel(rel)
	m.ensureParentDirs(rel)
	m.nodes[rel] = &memNode{isRegular: true, unreadable: true}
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
			IsRegular:       n.isRegular,
			IsSymlink:       n.isSymlink,
			IsBrokenSymlink: n.isBrokenSymlink,
			EscapesRoot:     n.escapesRoot,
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
	if n.unreadable {
		return nil, fs.ErrPermission
	}
	if n.isDir || !n.isRegular {
		return nil, errors.New("not a regular file")
	}
	cp := make([]byte, len(n.data))
	copy(cp, n.data)
	return cp, nil
}

func (m *MemoryFS) Open(rel string) (fs.File, error) {
	data, err := m.ReadFile(rel)
	if err != nil {
		return nil, err
	}
	return &memFile{
		name: pathpkg.Base(cleanRel(rel)),
		r:    bytes.NewReader(data),
		size: int64(len(data)),
	}, nil
}

func (m *MemoryFS) Stat(rel string) (contract.Entry, bool, error) {
	p := cleanRel(rel)
	n, ok := m.nodes[p]
	if !ok || n.isBrokenSymlink {
		return contract.Entry{}, false, nil
	}
	return contract.Entry{
		Path:        p,
		Name:        pathpkg.Base(p),
		IsDir:       n.isDir,
		IsRegular:   n.isRegular,
		IsSymlink:   n.isSymlink,
		EscapesRoot: n.escapesRoot,
		Size:        int64(len(n.data)),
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
		IsRegular:       n.isRegular,
		IsSymlink:       n.isSymlink,
		IsBrokenSymlink: n.isBrokenSymlink,
		EscapesRoot:     n.escapesRoot,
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
		isRegular: true,
		data:      cp,
	}
	m.writes[p] = cp
	return nil
}

type memFile struct {
	name string
	r    *bytes.Reader
	size int64
}

func (f *memFile) Stat() (fs.FileInfo, error) { return memFileInfo{name: f.name, size: f.size}, nil }
func (f *memFile) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *memFile) Close() error               { return nil }

var _ io.Reader = (*memFile)(nil)

type memFileInfo struct {
	name string
	size int64
}

func (i memFileInfo) Name() string       { return i.name }
func (i memFileInfo) Size() int64        { return i.size }
func (i memFileInfo) Mode() fs.FileMode  { return 0o644 }
func (i memFileInfo) ModTime() time.Time { return time.Time{} }
func (i memFileInfo) IsDir() bool        { return false }
func (i memFileInfo) Sys() any           { return nil }
