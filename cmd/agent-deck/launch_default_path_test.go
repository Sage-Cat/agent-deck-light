package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/asheshgoplani/agent-deck/internal/session"
)

// Tests for resolveLaunchPath — explicit paths, group settings and standalone
// defaults use the same order as add.
//
// Reuses the env isolation helpers from add_test.go (setupAddDefaultPathTest,
// writeAddUserConfig) so both commands are tested against the same harness.

func seedGroupWithDefaultPath(t *testing.T, profile, name, groupPath, defaultPath string) {
	t.Helper()

	storage, err := session.NewStorageWithProfile(profile)
	if err != nil {
		t.Fatalf("NewStorageWithProfile: %v", err)
	}
	groupTree := session.NewGroupTreeWithGroups(nil, []*session.GroupData{
		{Name: name, Path: groupPath, Expanded: true, DefaultPath: defaultPath},
	})
	if err := storage.SaveWithGroups(nil, groupTree); err != nil {
		t.Fatalf("SaveWithGroups: %v", err)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("Close storage: %v", err)
	}
}

// TestResolveLaunchPathExplicitDotStaysCwd pins that an explicit "." keeps
// its "right here" meaning even when a group default_path AND a global
// default_path are configured — the default chain must only apply when no
// path argument is given at all.
func TestResolveLaunchPathExplicitDotStaysCwd(t *testing.T) {
	home, cwd, profile := setupAddDefaultPathTest(t)
	groupDefault := filepath.Join(home, "group-home")
	globalDefault := filepath.Join(home, "global-home")
	for _, dir := range []string{groupDefault, globalDefault} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	writeAddUserConfig(t, home, `default_path = "`+globalDefault+`"`+"\n")
	seedGroupWithDefaultPath(t, profile, "Work", "work", groupDefault)

	location, err := resolveLaunchPath(".", "work", profile, false)
	if err != nil {
		t.Fatalf("resolveLaunchPath: %v", err)
	}
	if location.path != cwd {
		t.Fatalf(`explicit "." resolved to %q, want cwd %q`, location.path, cwd)
	}
}

func TestResolveLaunchPathExplicitPathIgnoresDefaults(t *testing.T) {
	home, _, profile := setupAddDefaultPathTest(t)
	groupDefault := filepath.Join(home, "group-home")
	globalDefault := filepath.Join(home, "global-home")
	explicitPath := filepath.Join(home, "explicit")
	for _, dir := range []string{groupDefault, globalDefault, explicitPath} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	writeAddUserConfig(t, home, `default_path = "`+globalDefault+`"`+"\n")
	seedGroupWithDefaultPath(t, profile, "Work", "work", groupDefault)

	location, err := resolveLaunchPath(explicitPath, "work", profile, false)
	if err != nil {
		t.Fatalf("resolveLaunchPath: %v", err)
	}
	if location.path != explicitPath {
		t.Fatalf("explicit path resolved to %q, want %q", location.path, explicitPath)
	}
}

// TestResolveLaunchPathGroupDefaultPrecedesGlobal pins the first chain link:
// a pathless launch into a group with a default_path lands there, ahead of
// the global config default_path. The selector is the group's display name
// ("Work", not "work") to pin resolveGroupPathForAdd canonicalization.
func TestResolveLaunchPathGroupDefaultPrecedesGlobal(t *testing.T) {
	home, _, profile := setupAddDefaultPathTest(t)
	groupDefault := filepath.Join(home, "group-home")
	globalDefault := filepath.Join(home, "global-home")
	for _, dir := range []string{groupDefault, globalDefault} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	writeAddUserConfig(t, home, `default_path = "`+globalDefault+`"`+"\n")
	seedGroupWithDefaultPath(t, profile, "Work", "work", groupDefault)

	location, err := resolveLaunchPath("", "Work", profile, false)
	if err != nil {
		t.Fatalf("resolveLaunchPath: %v", err)
	}
	if location.path != groupDefault {
		t.Fatalf("pathless launch resolved to %q, want group default_path %q", location.path, groupDefault)
	}
}

func TestResolveLaunchPathWithoutGroupUsesGlobalDefault(t *testing.T) {
	home, _, profile := setupAddDefaultPathTest(t)
	globalDefault := filepath.Join(home, "global-home")
	if err := os.Mkdir(globalDefault, 0o700); err != nil {
		t.Fatal(err)
	}
	writeAddUserConfig(t, home, `default_path = "`+globalDefault+`"`+"\n")

	location, err := resolveLaunchPath("", "", profile, false)
	if err != nil {
		t.Fatal(err)
	}
	if location.path != globalDefault {
		t.Fatalf("pathless launch resolved to %q, want global default_path %q", location.path, globalDefault)
	}
}

func TestResolveLaunchPathFallsBackToCwd(t *testing.T) {
	_, cwd, profile := setupAddDefaultPathTest(t)

	location, err := resolveLaunchPath("", "", profile, false)
	if err != nil {
		t.Fatalf("resolveLaunchPath: %v", err)
	}
	if location.path != cwd {
		t.Fatalf("pathless launch resolved to %q, want cwd %q", location.path, cwd)
	}
}
