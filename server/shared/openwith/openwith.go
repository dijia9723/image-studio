// Package openwith 处理 Windows 资源管理器通过“打开方式”传入的文件或文件夹。
// 它负责暂存待导入路径和遍历文件夹。
package openwith

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// FileEntry 是文件夹中可导入的单个文件。
type FileEntry struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Entry 是一次“打开方式”传入的顶层文件或文件夹。
type Entry struct {
	Kind  string      `json:"kind"`
	Path  string      `json:"path"`
	Name  string      `json:"name"`
	Size  int64       `json:"size,omitempty"`
	Files []FileEntry `json:"files,omitempty"`
}

var (
	mu      sync.Mutex
	pending []string
	roots   []string
)

// ExistingPaths 过滤启动参数，只保留真实存在的文件或文件夹，并转换为绝对路径。
func ExistingPaths(args []string, workingDir string) []string {
	paths := make([]string, 0, len(args))
	for _, arg := range args {
		arg = strings.TrimSpace(arg)
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		if workingDir != "" && !filepath.IsAbs(arg) {
			arg = filepath.Join(workingDir, arg)
		}
		info, err := os.Stat(arg)
		if err != nil || (!info.Mode().IsRegular() && !info.IsDir()) {
			continue
		}
		absolute, err := filepath.Abs(arg)
		if err != nil {
			absolute = arg
		}
		paths = append(paths, filepath.Clean(absolute))
	}
	return paths
}

// Push 暂存待导入路径，并授权后续按路径读取文件内容。
func Push(paths ...string) {
	if len(paths) == 0 {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	for _, path := range paths {
		cleaned := filepath.Clean(path)
		pending = append(pending, cleaned)
		roots = append(roots, cleaned)
	}
}

// Entries 取走全部待导入路径并展开为前端可直接消费的结构。
func Entries() ([]Entry, int) {
	mu.Lock()
	paths := pending
	pending = nil
	mu.Unlock()

	entries := make([]Entry, 0, len(paths))
	unreadable := 0
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			unreadable++
			continue
		}
		if info.IsDir() {
			files := make([]FileEntry, 0)
			collect(path, &files)
			entries = append(entries, Entry{Kind: "dir", Path: path, Name: info.Name(), Files: files})
			continue
		}
		entries = append(entries, Entry{Kind: "file", Path: path, Name: info.Name(), Size: info.Size()})
	}
	return entries, unreadable
}

// collect 递归收集文件夹内的文件，与拖拽文件夹时展开子目录的行为保持一致。
func collect(dir string, files *[]FileEntry) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, item := range items {
		full := filepath.Join(dir, item.Name())
		if item.IsDir() {
			collect(full, files)
			continue
		}
		info, err := item.Info()
		if err != nil {
			continue
		}
		*files = append(*files, FileEntry{Path: full, Name: info.Name(), Size: info.Size()})
	}
}

// Authorized 判断路径是否来自本次“打开方式”传入的文件或文件夹，避免接口读取任意本地文件。
func Authorized(path string) bool {
	cleaned := filepath.Clean(path)
	mu.Lock()
	defer mu.Unlock()
	for _, root := range roots {
		if strings.EqualFold(cleaned, root) {
			return true
		}
		if strings.HasPrefix(strings.ToLower(cleaned), strings.ToLower(root)+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}
