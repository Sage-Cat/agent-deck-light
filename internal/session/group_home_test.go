package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNewSessionGroupHomeIsPureAndUsesNestedGroup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	tree := NewGroupTree(nil)
	tree.AddSession(&Instance{ID: "old", GroupPath: "a/b", ProjectPath: t.TempDir()})
	for _, group := range []string{"a", "a/b"} {
		path, automatic, err := tree.NewSessionPathForGroup(group)
		if want := filepath.Join(home, "agent-deck", "groups", group); err != nil || path != want || !automatic {
			t.Fatalf("group home = %q, %t, %v; want automatic %q", path, automatic, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "agent-deck")); !os.IsNotExist(err) {
		t.Fatalf("preview touched the filesystem: %v", err)
	}
}

func TestNewSessionGroupHomeHonorsExplicitDefault(t *testing.T) {
	home, override := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	tree := NewGroupTree(nil)
	tree.AddSession(&Instance{ID: "old", GroupPath: "dev", ProjectPath: t.TempDir()})
	if !tree.SetDefaultPathForGroup("dev", override) {
		t.Fatal("group missing")
	}
	path, automatic, err := tree.NewSessionPathForGroup("dev")
	if err != nil || path != override || automatic {
		t.Fatalf("explicit path = %q, %v; want %q", path, err, override)
	}
	if _, err := os.Stat(filepath.Join(home, "agent-deck")); !os.IsNotExist(err) {
		t.Fatalf("explicit default created an automatic directory: %v", err)
	}
}

func TestEnsureGroupHomeCreatesPrivateDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for range 2 {
		path, err := EnsureGroupHome("a/b")
		if want := filepath.Join(home, "agent-deck", "groups", "a", "b"); err != nil || path != want {
			t.Fatalf("group home = %q, %v; want %q", path, err, want)
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Fatalf("group home permissions: %v, %v", info, err)
		}
	}
}

func TestEnsureGroupHomeRejectsInvalidPathsAndRedirects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, group := range []string{"", ".", "..", "a/../b", "/a", "a//b", "a/", "a\\b", "a\x00b"} {
		if _, err := EnsureGroupHome(group); !errors.Is(err, os.ErrInvalid) {
			t.Errorf("invalid group %q: %v", group, err)
		}
	}
	groups, err := EnsureGroupHome("valid")
	if err != nil {
		t.Fatal(err)
	}
	groups = filepath.Dir(groups)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(groups, "redirect")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(groups, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, group := range []string{"redirect/sub", "file/sub"} {
		if _, err := EnsureGroupHome(group); !errors.Is(err, os.ErrInvalid) {
			t.Errorf("non-directory %q: %v", group, err)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "sub")); !os.IsNotExist(err) {
		t.Fatalf("creation followed a symlink outside the group directory: %v", err)
	}
}
