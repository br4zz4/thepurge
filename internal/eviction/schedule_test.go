package eviction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"br4zz4/thepurge/config"
)

type schedEnv struct {
	home   string
	normal string
	hourly string
	daily  string
	state  string
	now    time.Time
}

func newSchedEnv(t *testing.T) *schedEnv {
	t.Helper()
	home := t.TempDir()
	for _, d := range []string{"Normal", "Hourly", "Daily"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := &schedEnv{
		home:  home,
		state: filepath.Join(t.TempDir(), "state", "schedule.json"),
		now:   time.Date(2026, 1, 10, 12, 30, 0, 0, time.Local),
	}
	e.refill(t)
	return e
}

func (e *schedEnv) refill(t *testing.T) {
	t.Helper()
	e.normal = writeFileIn(t, filepath.Join(e.home, "Normal"), "f", 100, time.Now())
	e.hourly = writeFileIn(t, filepath.Join(e.home, "Hourly"), "f", 100, time.Now())
	e.daily = writeFileIn(t, filepath.Join(e.home, "Daily"), "f", 100, time.Now())
}

func (e *schedEnv) cfg(hourly, daily string) *config.Config {
	return &config.Config{
		Storage: config.Storage{Volume: "/", ThresholdType: "percent", ThresholdValue: 15, SafetyMarginPercent: 5},
		EvictionTargets: config.EvictionTargets{
			SafeCaches: []config.Target{
				{Path: "~/Normal", Type: "cache"},
				{Path: "~/Hourly", Type: "cache", Schedule: hourly},
				{Path: "~/Daily", Type: "cache", Schedule: daily},
			},
		},
	}
}

func (e *schedEnv) opts(apply bool, free int64) EngineOptions {
	return EngineOptions{
		Apply:             apply,
		HomeDir:           e.home,
		DiskUsage:         fakeDiskUsage(free, 1000),
		ScheduleStatePath: e.state,
		Now:               func() time.Time { return e.now },
		Colima:            &fakeTrimmer{},
	}
}

func (e *schedEnv) seed(t *testing.T, st map[string]time.Time) {
	t.Helper()
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(e.state), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.state, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (e *schedEnv) readState(t *testing.T) map[string]time.Time {
	t.Helper()
	b, err := os.ReadFile(e.state)
	if err != nil {
		t.Fatalf("state not written: %v", err)
	}
	st := map[string]time.Time{}
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestRunScheduledOnlyRunsDueTargetAndRecordsPerTargetState(t *testing.T) {
	// arrange
	e := newSchedEnv(t)
	hourlyLast := e.now.Add(-2 * time.Hour)
	dailyLast := e.now.Add(-20 * time.Minute)
	e.seed(t, map[string]time.Time{"~/Hourly": hourlyLast, "~/Daily": dailyLast})

	// act
	res, err := Run(e.cfg("@hourly", "@daily"), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.ScheduledOnly || res.UnderThreshold {
		t.Errorf("ScheduledOnly=%v UnderThreshold=%v, want true/false", res.ScheduledOnly, res.UnderThreshold)
	}
	if exists(e.hourly) {
		t.Error("due target file should be deleted")
	}
	if !exists(e.daily) || !exists(e.normal) {
		t.Error("non-due and unscheduled files must be preserved above threshold")
	}
	if res.FreedBytes != 100 {
		t.Errorf("FreedBytes = %d, want 100", res.FreedBytes)
	}
	st := e.readState(t)
	if !st["~/Hourly"].Equal(e.now) {
		t.Errorf("hourly state = %v, want %v", st["~/Hourly"], e.now)
	}
	if !st["~/Daily"].Equal(dailyLast) {
		t.Errorf("daily state = %v, want unchanged %v", st["~/Daily"], dailyLast)
	}
}

func TestRunScheduledNoTargetDueIsUnderThreshold(t *testing.T) {
	// arrange
	e := newSchedEnv(t)
	last := e.now.Add(-20 * time.Minute)
	e.seed(t, map[string]time.Time{"~/Hourly": last, "~/Daily": last})

	// act
	res, err := Run(e.cfg("@hourly", "@daily"), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.UnderThreshold || res.ScheduledOnly {
		t.Errorf("UnderThreshold=%v ScheduledOnly=%v, want true/false", res.UnderThreshold, res.ScheduledOnly)
	}
	if !exists(e.hourly) || !exists(e.daily) || !exists(e.normal) {
		t.Error("nothing should be deleted")
	}
}

func TestRunScheduledNeverRanTargetsAreDueAndRecorded(t *testing.T) {
	// arrange
	e := newSchedEnv(t)

	// act
	res, err := Run(e.cfg("@hourly", "@daily"), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.ScheduledOnly {
		t.Fatal("expected scheduled-only pass")
	}
	if exists(e.hourly) || exists(e.daily) {
		t.Error("both never-run targets should be deleted")
	}
	if !exists(e.normal) {
		t.Error("unscheduled file must be preserved")
	}
	st := e.readState(t)
	if !st["~/Hourly"].Equal(e.now) || !st["~/Daily"].Equal(e.now) {
		t.Errorf("state = %v, want both = %v", st, e.now)
	}
	if _, ok := st["~/Normal"]; ok {
		t.Error("unscheduled target must not be in state")
	}
}

func TestRunHourlyRunsAgainAfterOneHour(t *testing.T) {
	// arrange
	e := newSchedEnv(t)
	if _, err := Run(e.cfg("@hourly", ""), e.opts(true, 500)); err != nil {
		t.Fatal(err)
	}
	e.refill(t)
	e.now = e.now.Add(20 * time.Minute)

	// act
	soon, err := Run(e.cfg("@hourly", ""), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !soon.UnderThreshold || !exists(e.hourly) {
		t.Errorf("within the same hour: UnderThreshold=%v, file exists=%v; want true/true", soon.UnderThreshold, exists(e.hourly))
	}

	// arrange
	e.now = e.now.Add(40 * time.Minute)

	// act
	later, err := Run(e.cfg("@hourly", ""), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !later.ScheduledOnly || exists(e.hourly) {
		t.Errorf("after 1h: ScheduledOnly=%v, file exists=%v; want true/false", later.ScheduledOnly, exists(e.hourly))
	}
}

func TestRunDailyScheduleWaitsForMidnight(t *testing.T) {
	// arrange
	e := newSchedEnv(t)
	if _, err := Run(e.cfg("", "@daily"), e.opts(true, 500)); err != nil {
		t.Fatal(err)
	}
	e.refill(t)
	e.now = time.Date(2026, 1, 10, 23, 30, 0, 0, time.Local)

	// act
	before, err := Run(e.cfg("", "@daily"), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !before.UnderThreshold {
		t.Error("before midnight should be UnderThreshold")
	}

	// arrange
	e.now = time.Date(2026, 1, 11, 0, 5, 0, 0, time.Local)

	// act
	after, err := Run(e.cfg("", "@daily"), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !after.ScheduledOnly || exists(e.daily) {
		t.Errorf("after midnight: ScheduledOnly=%v, file exists=%v; want true/false", after.ScheduledOnly, exists(e.daily))
	}
}

func TestRunScheduledDryRunDoesNotWriteState(t *testing.T) {
	// arrange
	e := newSchedEnv(t)

	// act
	res, err := Run(e.cfg("@hourly", "@daily"), e.opts(false, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.ScheduledOnly {
		t.Error("dry-run should still plan the scheduled pass")
	}
	if exists(e.state) {
		t.Error("dry-run must not write state")
	}
	if !exists(e.hourly) || !exists(e.daily) {
		t.Error("dry-run must not delete")
	}
}

func TestRunScheduledBelowThresholdProcessesAllAndRecordsAllScheduled(t *testing.T) {
	// arrange
	e := newSchedEnv(t)
	last := e.now.Add(-20 * time.Minute)
	e.seed(t, map[string]time.Time{"~/Hourly": last, "~/Daily": last})

	// act
	res, err := Run(e.cfg("@hourly", "@daily"), e.opts(true, 90))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if res.ScheduledOnly || res.UnderThreshold {
		t.Errorf("ScheduledOnly=%v UnderThreshold=%v, want false/false", res.ScheduledOnly, res.UnderThreshold)
	}
	if exists(e.normal) || exists(e.hourly) || exists(e.daily) {
		t.Error("all files should be deleted below threshold")
	}
	st := e.readState(t)
	if !st["~/Hourly"].Equal(e.now) || !st["~/Daily"].Equal(e.now) {
		t.Errorf("state = %v, want both = %v", st, e.now)
	}
}

func TestRunScheduledIgnoreThresholdProcessesAllAndRecords(t *testing.T) {
	// arrange
	e := newSchedEnv(t)
	o := e.opts(true, 500)
	o.IgnoreThreshold = true

	// act
	res, err := Run(e.cfg("@hourly", "@daily"), o)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if res.ScheduledOnly {
		t.Error("IgnoreThreshold should process all, not scheduled-only")
	}
	if exists(e.normal) || exists(e.hourly) || exists(e.daily) {
		t.Error("all files should be deleted with IgnoreThreshold")
	}
	if len(e.readState(t)) != 2 {
		t.Error("state should hold both scheduled targets")
	}
}

func TestRunWithoutScheduledTargetsNothingChanges(t *testing.T) {
	// arrange
	e := newSchedEnv(t)

	// act
	above, err := Run(e.cfg("", ""), e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !above.UnderThreshold || above.ScheduledOnly {
		t.Errorf("UnderThreshold=%v ScheduledOnly=%v, want true/false", above.UnderThreshold, above.ScheduledOnly)
	}
	if !exists(e.normal) || !exists(e.hourly) || !exists(e.daily) {
		t.Error("nothing should be deleted")
	}

	// act
	if _, err := Run(e.cfg("", ""), e.opts(true, 90)); err != nil {
		t.Fatal(err)
	}

	// assert
	if exists(e.state) {
		t.Error("state must not be written without scheduled targets")
	}
}

func TestRunScheduledOnlySkipsDockerPhase(t *testing.T) {
	// arrange
	e := newSchedEnv(t)
	cfg := e.cfg("@hourly", "")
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
	if !res.ScheduledOnly {
		t.Fatal("expected scheduled-only pass")
	}
	if len(fd.pruned) != 0 || fd.probed != 0 {
		t.Errorf("docker must not run in scheduled-only; pruned=%v probed=%d", fd.pruned, fd.probed)
	}
}

func TestRunScheduledGlobTargetUsesConfiguredPathAsStateKey(t *testing.T) {
	// arrange
	e := newSchedEnv(t)
	var files []string
	for _, n := range []string{"a", "b"} {
		d := filepath.Join(e.home, "G", n)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		files = append(files, writeFileIn(t, d, "f", 10, time.Now()))
	}
	cfg := &config.Config{
		Storage: config.Storage{Volume: "/", ThresholdType: "percent", ThresholdValue: 15, SafetyMarginPercent: 5},
		EvictionTargets: config.EvictionTargets{
			SafeCaches: []config.Target{{Path: "~/G/*", Type: "cache", Schedule: "@hourly"}},
		},
	}

	// act
	res, err := Run(cfg, e.opts(true, 500))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !res.ScheduledOnly {
		t.Fatal("expected scheduled-only pass")
	}
	for _, f := range files {
		if exists(f) {
			t.Errorf("%s should be deleted", f)
		}
	}
	st := e.readState(t)
	if len(st) != 1 || !st["~/G/*"].Equal(e.now) {
		t.Errorf("state = %v, want single key ~/G/*", st)
	}
}

func TestLoadScheduleConvertsFixedOffsetToLocalZone(t *testing.T) {
	// arrange
	path := filepath.Join(t.TempDir(), "schedule.json")
	if err := os.WriteFile(path, []byte(`{"~/A":"2026-01-10T09:30:00+05:00","~/B":"2026-01-10T04:30:00Z"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 1, 10, 4, 30, 0, 0, time.UTC)

	// act
	st := loadSchedule(path)

	// assert
	for _, k := range []string{"~/A", "~/B"} {
		got := st[k]
		if !got.Equal(want) {
			t.Errorf("%s = %v, want the same instant as %v", k, got, want)
		}
		if got.Location() != time.Local {
			t.Errorf("%s location = %v, want time.Local", k, got.Location())
		}
	}
}

func TestLoadScheduleMissingOrInvalidFileIsEmpty(t *testing.T) {
	// arrange
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	// act
	missing := loadSchedule(filepath.Join(dir, "none.json"))
	invalid := loadSchedule(bad)

	// assert
	if len(missing) != 0 || len(invalid) != 0 {
		t.Errorf("missing=%v invalid=%v, want both empty", missing, invalid)
	}
}
