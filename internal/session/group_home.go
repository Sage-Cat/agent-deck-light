package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NewSessionPathForGroup selects a new local session's working directory and
// reports whether its automatic home needs to be created when launching.
func (t *GroupTree) NewSessionPathForGroup(groupPath string) (path string, automatic bool, err error) {
	parts, err := groupHomeParts(groupPath)
	if err != nil {
		return "", false, err
	}
	if t != nil {
		if path, explicit := t.ExplicitDefaultPathForGroup(groupPath); explicit {
			return path, false, nil
		}
	}
	path, err = groupHome(parts, false)
	return path, err == nil, err
}

// EnsureGroupHome creates the automatic group directory at launch time.
func EnsureGroupHome(groupPath string) (string, error) {
	parts, err := groupHomeParts(groupPath)
	if err != nil {
		return "", err
	}
	return groupHome(parts, true)
}

func groupHomeParts(groupPath string) ([]string, error) {
	parts := strings.Split(groupPath, "/")
	for _, part := range parts {
		if part == "." || part == ".." || !filepath.IsLocal(part) || strings.ContainsAny(part, "\\\x00") {
			return nil, fmt.Errorf("invalid group path %q: %w", groupPath, os.ErrInvalid)
		}
	}
	return append([]string{"agent-deck", "groups"}, parts...), nil
}

func groupHome(parts []string, create bool) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("home directory must be absolute: %w", os.ErrInvalid)
	}
	path := filepath.Join(home, filepath.Join(parts...))
	if !create {
		return path, nil
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return "", fmt.Errorf("open home directory: %w", err)
	}
	defer func() { _ = root.Close() }()
	for _, part := range parts {
		child, err := openGroupHomeDirectory(root, part)
		if err != nil {
			return "", fmt.Errorf("create group home %q: %w", path, err)
		}
		_ = root.Close()
		root = child
	}
	return path, nil
}

func openGroupHomeDirectory(root *os.Root, name string) (*os.Root, error) {
	if err := root.Mkdir(name, 0o700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	entry, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !entry.IsDir() {
		return nil, fmt.Errorf("%q must be a directory: %w", name, os.ErrInvalid)
	}
	child, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := child.Stat(".")
	if err != nil || !os.SameFile(entry, opened) {
		_ = child.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("directory %q changed during creation: %w", name, os.ErrInvalid)
	}
	return child, nil
}
