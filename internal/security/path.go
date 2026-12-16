package security

import (
	"os"
	"path/filepath"
	"strings"
)

// IsSafePath validates that userPath is within baseDir to prevent path traversal attacks
func IsSafePath(baseDir, userPath string) (bool, error) {
	absBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return false, err
	}

	absUserPath, err := filepath.Abs(userPath)
	if err != nil {
		return false, err
	}

	rel, err := filepath.Rel(absBaseDir, absUserPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false, nil
	}
	if rel == "." {
		return true, nil
	}
	// Check existing components, including dangling links. Uploads may create the remaining suffix.
	for _, name := range strings.Split(rel, string(filepath.Separator)) {
		absBaseDir = filepath.Join(absBaseDir, name)
		info, err := os.Lstat(absBaseDir)
		if os.IsNotExist(err) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return false, nil
		}
	}
	return true, nil
}

// AllowedPath applies the server's dotfile policy to every component below the root.
func AllowedPath(base, path string, disableHidden bool) (bool, error) {
	ok, err := IsSafePath(base, path)
	if !ok || err != nil || !disableHidden {
		return ok, err
	}
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return false, err
	}
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			if strings.HasPrefix(part, ".") {
				return false, nil
			}
		}
	}
	return true, nil
}
