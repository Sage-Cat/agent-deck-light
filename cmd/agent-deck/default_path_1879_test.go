package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/session"
)

// A group home replaces the former recent-session guess for creation. Keep
// the distinction between configured and derived paths in group inspection.

// seedGroupWithSession stores a group with an EMPTY default_path plus one
// session sitting in sessionPath, mimicking the issue's repro state.
func seedGroupWithSession(t *testing.T, profile, name, groupPath, sessionPath string) {
	t.Helper()

	storage, err := session.NewStorageWithProfile(profile)
	if err != nil {
		t.Fatalf("NewStorageWithProfile: %v", err)
	}
	inst := session.NewInstanceWithGroupAndTool("existing", sessionPath, groupPath, "claude")
	inst.LastAccessedAt = time.Now()
	instances := []*session.Instance{inst}

	groupTree := session.NewGroupTreeWithGroups(instances, []*session.GroupData{
		{Name: name, Path: groupPath, Expanded: true, DefaultPath: ""},
	})
	if err := storage.SaveWithGroups(instances, groupTree); err != nil {
		t.Fatalf("SaveWithGroups: %v", err)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("Close storage: %v", err)
	}
}

// addedSessionPathByTitle returns the ProjectPath of the stored session with
// the given title. Unlike onlyAddedSessionPath it tolerates pre-seeded
// sessions.
func addedSessionPathByTitle(t *testing.T, profile, title string) string {
	t.Helper()

	storage, err := session.NewStorageWithProfile(profile)
	if err != nil {
		t.Fatalf("NewStorageWithProfile: %v", err)
	}
	defer storage.Close()
	instances, _, err := storage.LoadWithGroups()
	if err != nil {
		t.Fatalf("LoadWithGroups: %v", err)
	}
	for _, inst := range instances {
		if inst.Title == title {
			return inst.ProjectPath
		}
	}
	t.Fatalf("no stored session titled %q (loaded %d sessions)", title, len(instances))
	return ""
}

func TestResolveLaunchPathPrefersGroupHomeOverRecentAndGlobalPaths(t *testing.T) {
	home, _, profile := setupAddDefaultPathTest(t)
	globalDefault := filepath.Join(home, "global-home")
	otherProject := filepath.Join(home, "some-other-project")
	for _, dir := range []string{globalDefault, otherProject} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	writeAddUserConfig(t, home, `default_path = "`+globalDefault+`"`+"\n")
	seedGroupWithSession(t, profile, "MyGroup", "my-group", otherProject)

	location, err := resolveLaunchPath("", "my-group", profile, false)
	if err != nil {
		t.Fatalf("resolveLaunchPath: %v", err)
	}
	want := filepath.Join(home, "agent-deck", "groups", "my-group")
	if location.path != want {
		t.Fatalf("pathless launch resolved to %q, want group home %q", location.path, want)
	}
	if _, err := os.Lstat(want); !os.IsNotExist(err) {
		t.Fatalf("resolving the path created the group home: %v", err)
	}
}

func TestResolveLaunchPathForWorktreeSkipsGroupHome(t *testing.T) {
	home, cwd, profile := setupAddDefaultPathTest(t)
	seedGroupWithSession(t, profile, "MyGroup", "my-group", t.TempDir())

	location, err := resolveLaunchPath("", "my-group", profile, true)
	if err != nil {
		t.Fatalf("resolveLaunchPath: %v", err)
	}
	if location.path != cwd {
		t.Fatalf("worktree source = %q, want cwd %q", location.path, cwd)
	}
	if err := location.ensureGroupHome(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(home, "agent-deck")); !os.IsNotExist(err) {
		t.Fatalf("worktree path resolution created a group home: %v", err)
	}
}

// TestResolveLaunchPathExplicitGroupDefaultStillWins guards the fix from
// over-correcting: an explicit per-group default_path must still beat the
// global one even when the group also holds sessions elsewhere.
func TestResolveLaunchPathExplicitGroupDefaultStillWins(t *testing.T) {
	home, _, profile := setupAddDefaultPathTest(t)
	groupDefault := filepath.Join(home, "group-home")
	globalDefault := filepath.Join(home, "global-home")
	otherProject := filepath.Join(home, "some-other-project")
	for _, dir := range []string{groupDefault, globalDefault, otherProject} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	writeAddUserConfig(t, home, `default_path = "`+globalDefault+`"`+"\n")

	storage, err := session.NewStorageWithProfile(profile)
	if err != nil {
		t.Fatalf("NewStorageWithProfile: %v", err)
	}
	inst := session.NewInstanceWithGroupAndTool("existing", otherProject, "my-group", "claude")
	inst.LastAccessedAt = time.Now()
	instances := []*session.Instance{inst}
	groupTree := session.NewGroupTreeWithGroups(instances, []*session.GroupData{
		{Name: "MyGroup", Path: "my-group", Expanded: true, DefaultPath: groupDefault},
	})
	if err := storage.SaveWithGroups(instances, groupTree); err != nil {
		t.Fatalf("SaveWithGroups: %v", err)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("Close storage: %v", err)
	}

	location, err := resolveLaunchPath("", "my-group", profile, false)
	if err != nil {
		t.Fatalf("resolveLaunchPath: %v", err)
	}
	if location.path != groupDefault {
		t.Fatalf("pathless launch resolved to %q, want the explicit group default_path %q", location.path, groupDefault)
	}
}

func TestHandleAddCreatesGroupHome(t *testing.T) {
	home, _, profile := setupAddDefaultPathTest(t)
	globalDefault := filepath.Join(home, "global-home")
	if err := os.Mkdir(globalDefault, 0o700); err != nil {
		t.Fatal(err)
	}
	writeAddUserConfig(t, home, `default_path = "`+globalDefault+`"`+"\n")
	seedGroupWithSession(t, profile, "MyGroup", "my-group", t.TempDir())

	want := filepath.Join(home, "agent-deck", "groups", "my-group")
	for _, title := range []string{"first", "second"} {
		handleAdd(profile, []string{"--group", "my-group", "--no-parent", "--title", title, "--quiet"})
		if got := addedSessionPathByTitle(t, profile, title); got != want {
			t.Fatalf("pathless add resolved to %q, want group home %q", got, want)
		}
		info, err := os.Stat(want)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("group home mode = %v, want 0700", info.Mode().Perm())
		}
	}
	storage, err := session.NewStorageWithProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	instances, groups, err := storage.LoadWithGroups()
	if err != nil {
		t.Fatal(err)
	}
	if path, explicit := session.NewGroupTreeWithGroups(instances, groups).ExplicitDefaultPathForGroup("my-group"); explicit {
		t.Fatalf("automatic home was saved as default_path %q", path)
	}
}

// TestDescribeGroupDefaultPathDistinguishesDerivedFromExplicit pins the second
// half of #1879: `group show`/`create`/`update` must not present the
// most-recent-session guess as if it were the group's configured default_path.
func TestDescribeGroupDefaultPathDistinguishesDerivedFromExplicit(t *testing.T) {
	inst := session.NewInstanceWithGroupAndTool("existing", "/home/user/some-other-project", "my-group", "claude")
	inst.LastAccessedAt = time.Now()
	instances := []*session.Instance{inst}

	t.Run("derived", func(t *testing.T) {
		tree := session.NewGroupTreeWithGroups(instances, []*session.GroupData{
			{Name: "MyGroup", Path: "my-group", Expanded: true, DefaultPath: ""},
		})

		got := describeGroupDefaultPath(tree, "my-group")
		if got.Source != "recent_session" {
			t.Fatalf("Source = %q, want %q", got.Source, "recent_session")
		}
		if got.Effective != "/home/user/some-other-project" {
			t.Fatalf("Effective = %q, want %q", got.Effective, "/home/user/some-other-project")
		}
		if got.Explicit != "" {
			t.Fatalf("Explicit = %q, want \"\": no default_path is configured on this group", got.Explicit)
		}
		if !strings.Contains(got.Display(), "derived") {
			t.Fatalf("Display() = %q, want it to mark the value as derived", got.Display())
		}
	})

	t.Run("explicit", func(t *testing.T) {
		tree := session.NewGroupTreeWithGroups(instances, []*session.GroupData{
			{Name: "MyGroup", Path: "my-group", Expanded: true, DefaultPath: "/home/user/configured"},
		})

		got := describeGroupDefaultPath(tree, "my-group")
		if got.Source != "explicit" {
			t.Fatalf("Source = %q, want %q", got.Source, "explicit")
		}
		if got.Effective != "/home/user/configured" || got.Explicit != "/home/user/configured" {
			t.Fatalf("got Effective=%q Explicit=%q, want both %q", got.Effective, got.Explicit, "/home/user/configured")
		}
		if strings.Contains(got.Display(), "derived") {
			t.Fatalf("Display() = %q, must not annotate a configured default_path as derived", got.Display())
		}
	})

	t.Run("none", func(t *testing.T) {
		tree := session.NewGroupTreeWithGroups(nil, []*session.GroupData{
			{Name: "Empty", Path: "empty", Expanded: true},
		})

		got := describeGroupDefaultPath(tree, "empty")
		if got.Source != "none" || got.Effective != "" || got.Explicit != "" {
			t.Fatalf("got %+v, want an empty report with Source %q", got, "none")
		}
		if got.Display() != "(none)" {
			t.Fatalf("Display() = %q, want %q", got.Display(), "(none)")
		}
	})
}

func TestHandleAddWithExplicitPathOrSSHSkipsGroupHome(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
	}{
		{name: "explicit cwd", args: []string{"."}},
		{name: "remote path", args: []string{"--ssh", "test-host", "--remote-path", "/srv/project"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home, cwd, profile := setupAddDefaultPathTest(t)
			seedGroupWithSession(t, profile, "MyGroup", "my-group", t.TempDir())
			handleAdd(profile, append([]string{"--group", "my-group", "--no-parent", "--title", "explicit", "--quiet"}, tt.args...))
			if got := addedSessionPathByTitle(t, profile, "explicit"); got != cwd {
				t.Fatalf("session project path = %q, want %q", got, cwd)
			}
			if _, err := os.Lstat(filepath.Join(home, "agent-deck")); !os.IsNotExist(err) {
				t.Fatalf("add created a local group home: %v", err)
			}
		})
	}
}
