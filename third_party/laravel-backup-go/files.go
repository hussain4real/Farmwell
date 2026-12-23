package backup

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Manifest struct {
	Files []string
	// Root holds generated files whose archive names are relative to this path.
	Root string
}

func (m *Manifest) Add(files ...string) {
	for _, name := range files {
		if name != "" && !slices.Contains(m.Files, name) {
			m.Files = append(m.Files, name)
		}
	}
}

// FileSelection includes dotfiles and empty directories. Exclusions match
// complete paths and directory descendants, never similarly prefixed siblings.
type FileSelection struct {
	Include                     []string
	Exclude                     []string
	RelativePath                string
	FollowLinks                 bool
	IgnoreUnreadableDirectories bool
}

func (s FileSelection) Select(ctx context.Context) ([]string, error) {
	var excluded []string
	for _, pattern := range s.Exclude {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		if len(matches) == 0 {
			matches = []string{pattern}
		}
		for _, name := range matches {
			excluded = append(excluded, absolute(".", name))
			if resolved, err := filepath.EvalSymlinks(name); err == nil {
				excluded = append(excluded, resolved)
			}
		}
	}
	seen := map[string]bool{}
	roots := map[string]bool{}
	for _, name := range s.Include {
		roots[absolute(".", name)] = true
	}
	var files []string
	var walk func(string, map[string]bool) error
	walk = func(name string, ancestors map[string]bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := os.Lstat(name)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 && !s.FollowLinks {
			return nil
		}
		resolved, err := filepath.EvalSymlinks(name)
		if err != nil {
			return err
		}
		for _, exclude := range excluded {
			if within(exclude, name) || within(exclude, resolved) {
				return nil
			}
		}
		if info.Mode()&os.ModeSymlink != 0 {
			info, err = os.Stat(name)
			if err != nil {
				return err
			}
		}
		if seen[name] {
			return nil
		}
		seen[name] = true
		if info.IsDir() {
			if ancestors[resolved] {
				return fmt.Errorf("backup: symlink cycle at %q", name)
			}
			entries, err := os.ReadDir(name)
			if err != nil {
				if s.IgnoreUnreadableDirectories && os.IsPermission(err) {
					return nil
				}
				return err
			}
			ancestors[resolved] = true
			defer delete(ancestors, resolved)
			if !roots[name] {
				files = append(files, name)
			}
			for _, entry := range entries {
				if err := walk(filepath.Join(name, entry.Name()), ancestors); err != nil {
					return err
				}
			}
		} else if info.Mode().IsRegular() {
			files = append(files, name)
		} else {
			return &fs.PathError{Op: "backup", Path: name, Err: fmt.Errorf("not a regular file or directory")}
		}
		return nil
	}
	for _, name := range s.Include {
		if err := walk(absolute(".", name), map[string]bool{}); err != nil {
			return nil, err
		}
	}
	slices.Sort(files)
	return files, nil
}

func within(parent, name string) bool {
	rel, err := filepath.Rel(parent, name)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
