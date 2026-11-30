package codex

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func Installed() bool {
	_, err := executablePath()
	return err == nil
}

func executablePath() (string, error) {
	if custom := os.Getenv("IMAGE_STUDIO_CODEX_BIN"); filepath.IsAbs(custom) {
		if path, err := exec.LookPath(custom); err == nil {
			return path, nil
		}
		return "", ErrMissing
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		return "", ErrMissing
	}
	if native := npmBinary(path); native != "" {
		return native, nil
	}
	if runtime.GOOS == "windows" && filepath.Ext(path) != ".exe" {
		if native, err := exec.LookPath("codex.exe"); err == nil {
			return native, nil
		}
		return "", ErrMissing
	}
	return path, nil
}

// The official npm package ships a native executable next to its shim.
// Start it directly so cancellation stops the App Server process itself.
func npmBinary(shim string) string {
	bin := "codex"
	platform := runtime.GOOS
	if platform == "windows" {
		bin = "codex.exe"
		platform = "win32"
	}
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	packageName := "codex-" + platform + "-" + arch
	roots := []string{filepath.Join(filepath.Dir(shim), "node_modules", "@openai", "codex")}
	if real, err := filepath.EvalSymlinks(shim); err == nil && filepath.Base(real) == "codex.js" {
		roots = append(roots, filepath.Dir(filepath.Dir(real)))
	}
	for _, root := range roots {
		for _, vendor := range []string{
			filepath.Join(root, "node_modules", "@openai", packageName, "vendor"),
			filepath.Join(filepath.Dir(root), packageName, "vendor"),
			filepath.Join(root, "vendor"),
		} {
			matches, _ := filepath.Glob(filepath.Join(vendor, "*", "bin", bin))
			if len(matches) > 0 {
				return matches[0]
			}
		}
	}
	return ""
}
