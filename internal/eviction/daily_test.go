package eviction

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"br4zz4/thepurge/config"
)

type dailyEnv struct {
	home      string
	normal    string
	daily     string
	state     string
	now       time.Time
}

func newDailyEnv(t *testing.T) *dailyEnv {
	t.Helper()
	home := t.TempDir()
	for _, d := range []string{"Normal", "Daily"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &dailyEnv{
		home:   home,
		normal: writeFileIn(t, filepath.Join(home, "Normal"), "f", 100, time.Now()),
		daily:  writeFileIn(t, filepath.Join(home, "Daily"), "f", 100, time.Now()),
		state:  filepath.Join(t.TempDir(), "state", "daily.json"),
		now:    time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
	}
}

func (e *dailyEnv) cfg(daily bool) *config.Config {
	return &config.Config{
		Storage: config.Storage{Volume: "/", ThresholdType: "percent", ThresholdValue: 15, SafetyMarginPercent: 5},
		EvictionTargets: config.EvictionTargets{
			SafeCaches: []config.Target{
				{Path: "~/Normal", Type: "cache"},
				{Path: "~/Daily", Type: "cache", Daily: daily},
			},
		},
	}
}

func (e *dailyEnv) opts(apply bool, free int64) EngineOptions {
	return EngineOptions{
		Apply:          apply,
		HomeDir:        e.home,
		DiskUsage:      fakeDiskUsage(free, 1000),
		DailyStatePath: e.state,
		Now:            func() time.Time { return e.now },
		Colima:         &fakeTrimmer{},
	}
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestRunDailyOnlyAboveThresholdEvictsOnlyDailyAndRecordsState(t *testing.T) {
	// arrange
	e := newDailyEnv(t)

	// act
	res, err := Run(e.cfg(true), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.DailyOnly || res.UnderThreshold {
		t.Errorf("DailyOnly=%v UnderThreshold=%v, want true/false", res.DailyOnly, res.UnderThreshold)
	}
	if exists(e.daily) {
		t.Error("daily file should be deleted")
	}
	if !exists(e.normal) {
		t.Error("non-daily file must be preserved above threshold")
	}
	if res.FreedBytes != 100 {
		t.Errorf("FreedBytes = %d, want 100", res.FreedBytes)
	}
	if !exists(e.state) {
		t.Error("daily state should be written on apply")
	}
}

func TestRunDailySecondPassWithin24hIsUnderThreshold(t *testing.T) {
	// arrange
	e := newDailyEnv(t)
	if _, err := Run(e.cfg(true), e.opts(true, 500)); err != nil {
		t.Fatal(err)
	}
	p := writeFileIn(t, filepath.Join(e.home, "Daily"), "g", 50, time.Now())
	e.now = e.now.Add(23 * time.Hour)

	// act
	res, err := Run(e.cfg(true), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.UnderThreshold || res.DailyOnly {
		t.Errorf("UnderThreshold=%v DailyOnly=%v, want true/false", res.UnderThreshold, res.DailyOnly)
	}
	if !exists(p) {
		t.Error("file must be preserved within 24h")
	}
}

func TestRunDailyRunsAgainAfter25h(t *testing.T) {
	// arrange
	e := newDailyEnv(t)
	if _, err := Run(e.cfg(true), e.opts(true, 500)); err != nil {
		t.Fatal(err)
	}
	p := writeFileIn(t, filepath.Join(e.home, "Daily"), "g", 50, time.Now())
	e.now = e.now.Add(25 * time.Hour)

	// act
	res, err := Run(e.cfg(true), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.DailyOnly {
		t.Error("DailyOnly should be true after 25h")
	}
	if exists(p) {
		t.Error("daily file should be deleted after 25h")
	}
}

func TestRunDailyDryRunDoesNotWriteState(t *testing.T) {
	// arrange
	e := newDailyEnv(t)

	// act
	res, err := Run(e.cfg(true), e.opts(false, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.DailyOnly {
		t.Error("dry-run should still plan daily-only")
	}
	if exists(e.state) {
		t.Error("dry-run must not write state")
	}
	if !exists(e.daily) {
		t.Error("dry-run must not delete")
	}
}

func TestRunDailyBelowThresholdProcessesAllAndRecordsState(t *testing.T) {
	// arrange
	e := newDailyEnv(t)

	// act
	res, err := Run(e.cfg(true), e.opts(true, 90))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if res.DailyOnly || res.UnderThreshold {
		t.Errorf("DailyOnly=%v UnderThreshold=%v, want false/false", res.DailyOnly, res.UnderThreshold)
	}
	if exists(e.normal) || exists(e.daily) {
		t.Error("both files should be deleted below threshold")
	}
	if !exists(e.state) {
		t.Error("state should be written below threshold when a daily target exists")
	}
}

func TestRunDailyIgnoreThresholdRecordsState(t *testing.T) {
	// arrange
	e := newDailyEnv(t)
	o := e.opts(true, 500)
	o.IgnoreThreshold = true

	// act
	res, err := Run(e.cfg(true), o)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if res.DailyOnly {
		t.Error("IgnoreThreshold should process all, not daily-only")
	}
	if exists(e.normal) || exists(e.daily) {
		t.Error("both files should be deleted with IgnoreThreshold")
	}
	if !exists(e.state) {
		t.Error("state should be written")
	}
}

func TestRunWithoutDailyTargetsNothingChanges(t *testing.T) {
	// arrange
	e := newDailyEnv(t)

	// act
	res, err := Run(e.cfg(false), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.UnderThreshold || res.DailyOnly {
		t.Errorf("UnderThreshold=%v DailyOnly=%v, want true/false", res.UnderThreshold, res.DailyOnly)
	}
	if !exists(e.normal) || !exists(e.daily) {
		t.Error("nothing should be deleted")
	}
	if exists(e.state) {
		t.Error("state must not be written without daily targets")
	}
}

func TestRunWithoutDailyTargetsBelowThresholdWritesNoState(t *testing.T) {
	// arrange
	e := newDailyEnv(t)

	// act
	_, err := Run(e.cfg(false), e.opts(true, 90))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if exists(e.state) {
		t.Error("state must not be written without daily targets")
	}
}

func TestRunDailyOnlySkipsDockerPhase(t *testing.T) {
	// arrange
	e := newDailyEnv(t)
	cfg := e.cfg(true)
	cfg.Docker = config.Docker{Enabled: true, DanglingImages: true, BuilderCache: true}
	fd := newFakeDocker()
	o := e.opts(true, 500)
	o.Docker = fd

	// act
	res, err := Run(cfg, o)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.DailyOnly {
		t.Fatal("expected daily-only pass")
	}
	if len(fd.pruned) != 0 || fd.probed != 0 {
		t.Errorf("docker must not run in daily-only; pruned=%v probed=%d", fd.pruned, fd.probed)
	}
}
