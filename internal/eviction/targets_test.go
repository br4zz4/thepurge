package eviction

import (
	"os"
	"path/filepath"
	"testing"

	"br4zz4/thepurge/config"
)

// testTarget builds a Target with the given path and subfolders to keep tests terse.
func mkTarget(path string, subfolders ...string) config.Target {
	return config.Target{Path: path, Type: "cache", Subfolders: subfolders}
}

func TestResolveTargetsExpandsHome(t *testing.T) {
	home := t.TempDir()
	// Simulate ~/Library/Application Support/App/Cache via HOME override.
	if err := os.MkdirAll(filepath.Join(home, "Library/Application Support/App/Cache"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		EvictionTargets: config.EvictionTargets{
			SafeCaches: []config.Target{mkTarget("~/Library/Application Support/App")},
		},
	}
	items, err := ResolveTargets(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	want := filepath.Join(home, "Library/Application Support/App")
	if items[0].Path != want {
		t.Errorf("resolved path = %q, want %q", items[0].Path, want)
	}
}

func TestResolveTargetsSubfolders(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, "App")
	if err := os.MkdirAll(filepath.Join(base, "Cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "Other"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		EvictionTargets: config.EvictionTargets{
			SafeCaches: []config.Target{mkTarget("~/App", "Cache")},
		},
	}
	items, err := ResolveTargets(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	want := filepath.Join(home, "App", "Cache")
	if items[0].Path != want {
		t.Errorf("item path = %q, want %q", items[0].Path, want)
	}
}

func TestResolveTargetsSubfolderMissing(t *testing.T) {
	home := t.TempDir()
	// App exists, but the "Cache" subfolder does not.
	if err := os.MkdirAll(filepath.Join(home, "App"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		EvictionTargets: config.EvictionTargets{
			SafeCaches: []config.Target{mkTarget("~/App", "Cache")},
		},
	}
	items, err := ResolveTargets(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Errorf("got %d items, want 0 (subfolder missing)", len(items))
	}
}

func TestResolveTargetsEnabledOrphans(t *testing.T) {
	home := t.TempDir()
	orphan := filepath.Join(home, "Application Support/Cursor")
	if err := os.MkdirAll(orphan, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		EvictionTargets: config.EvictionTargets{
			EnabledOrphanApps: []string{"~/Application Support/Cursor"},
		},
	}
	items, err := ResolveTargets(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1 orphan enabled", len(items))
	}
	if items[0].Orphan != true {
		t.Errorf("item Orphan = %v, want true; got %+v", items[0].Orphan, items[0])
	}
	// Whole-folder orphan is a single delete root; subfolders stay empty.
	if items[0].Subfolders != nil && len(items[0].Subfolders) != 0 {
		t.Errorf("orphan item should have empty subfolders, got %v", items[0].Subfolders)
	}
}

func TestResolveTargetsNone(t *testing.T) {
	cfg := &config.Config{EvictionTargets: config.EvictionTargets{}}
	items, err := ResolveTargets(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Errorf("got %d items, want 0", len(items))
	}
}

func TestResolveTargetsVolatileApps(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, "Library/Application Support/TestApp")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		EvictionTargets: config.EvictionTargets{
			VolatileApps: []config.Target{
				{Path: "~/Library/Application Support/TestApp", Type: "cache", BundleID: "com.test.TestApp"},
			},
		},
	}
	items, err := ResolveTargets(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	if items[0].BundleID != "com.test.TestApp" {
		t.Errorf("BundleID = %q, want com.test.TestApp", items[0].BundleID)
	}
	if !items[0].RespectRunning {
		t.Error("RespectRunning should be true for volatile apps")
	}
}

func TestResolveTargetsVolatileAppsNoBundle(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, "Library/Application Support/Arc")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		EvictionTargets: config.EvictionTargets{
			VolatileApps: []config.Target{
				{Path: "~/Library/Application Support/Arc", Type: "cache"},
			},
		},
	}
	items, err := ResolveTargets(cfg, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}
	// Should derive process names from path basename.
	if len(items[0].ProcessNames) == 0 || items[0].ProcessNames[0] != "Arc" {
		t.Errorf("ProcessNames = %v, want [Arc]", items[0].ProcessNames)
	}
}

// TestItemFieldsAreExported guards the fields eviction logic reads, so a rename
// or unexport breaks the build instead of silently degrading.
func TestItemFieldsAreExported(t *testing.T) {
	_ = Item{
		Path: "p", Type: "cache", Subfolders: []string{"a"}, Orphan: false,
		BundleID: "b", ProcessNames: []string{"p"}, RespectRunning: true,
	}
}

func mkdirs(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExpandGlobsMultipleMatches(t *testing.T) {
	// arrange
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "wt", "a", "cache"), filepath.Join(root, "wt", "b", "cache"))
	tgt := config.Target{Path: filepath.Join(root, "wt", "*", "cache"), Type: "cache", MinAgeDays: 3, Schedule: "@daily"}

	// act
	got := expandGlobs(tgt, "/unused")

	// assert
	if len(got) != 2 {
		t.Fatalf("got %d targets, want 2", len(got))
	}
	for i, name := range []string{"a", "b"} {
		if want := filepath.Join(root, "wt", name, "cache"); got[i].Path != want {
			t.Errorf("got[%d].Path = %q, want %q", i, got[i].Path, want)
		}
		if got[i].MinAgeDays != 3 || got[i].Schedule != "@daily" || got[i].Type != "cache" {
			t.Errorf("got[%d] lost fields: %+v", i, got[i])
		}
	}
}

func TestExpandGlobsNoMatches(t *testing.T) {
	// arrange
	root := t.TempDir()

	// act
	got := expandGlobs(config.Target{Path: filepath.Join(root, "nope", "*")}, "/unused")

	// assert
	if len(got) != 0 {
		t.Errorf("got %d targets, want 0", len(got))
	}
}

func TestExpandGlobsWithoutGlobReturnsUnchanged(t *testing.T) {
	// arrange
	tgt := config.Target{Path: "/does/not/exist", Type: "log"}

	// act
	got := expandGlobs(tgt, "/unused")

	// assert
	if len(got) != 1 || got[0].Path != tgt.Path {
		t.Errorf("got %+v, want the target unchanged", got)
	}
}

func TestExpandGlobsExpandsHomeBeforeGlob(t *testing.T) {
	// arrange
	home := t.TempDir()
	mkdirs(t, filepath.Join(home, "work", "x"), filepath.Join(home, "work", "y"))

	// act
	got := expandGlobs(config.Target{Path: "~/work/*"}, home)

	// assert
	if len(got) != 2 {
		t.Fatalf("got %d targets, want 2", len(got))
	}
	if got[0].Path != filepath.Join(home, "work", "x") || got[1].Path != filepath.Join(home, "work", "y") {
		t.Errorf("unexpected paths: %q, %q", got[0].Path, got[1].Path)
	}
}

func TestResolveTargetsGlobYieldsItemPerMatchWithFields(t *testing.T) {
	// arrange
	home := t.TempDir()
	mkdirs(t, filepath.Join(home, "w", "a"), filepath.Join(home, "w", "b"))
	cfg := &config.Config{EvictionTargets: config.EvictionTargets{
		SafeCaches: []config.Target{{Path: "~/w/*", Type: "cache", MinAgeDays: 2, Schedule: "@daily"}},
	}}

	// act
	items, err := ResolveTargets(cfg, home)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	for _, it := range items {
		if it.MinAgeDays != 2 || it.Schedule != "@daily" || it.ScheduleKey != "~/w/*" {
			t.Errorf("item %q: MinAgeDays=%d Schedule=%q Key=%q", it.Path, it.MinAgeDays, it.Schedule, it.ScheduleKey)
		}
	}
}

func TestResolveTargetsGlobWithoutMatchesYieldsNoItems(t *testing.T) {
	// arrange
	home := t.TempDir()
	cfg := &config.Config{EvictionTargets: config.EvictionTargets{
		SafeCaches: []config.Target{{Path: "~/missing/*", Type: "cache"}},
	}}

	// act
	items, err := ResolveTargets(cfg, home)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Errorf("got %d items, want 0", len(items))
	}
}
