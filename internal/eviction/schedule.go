package eviction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"br4zz4/thepurge/config"
	"br4zz4/thepurge/internal/cron"
)

func scheduledTargets(cfg *config.Config) []config.Target {
	var out []config.Target
	for _, list := range [][]config.Target{cfg.EvictionTargets.SafeCaches, cfg.EvictionTargets.Logs, cfg.EvictionTargets.VolatileApps} {
		for _, t := range list {
			if t.Schedule != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

func scheduleStatePath(opts EngineOptions, home string) string {
	if opts.ScheduleStatePath != "" {
		return opts.ScheduleStatePath
	}
	return filepath.Join(home, ".local", "state", "thepurge", "schedule.json")
}

func scheduleNow(opts EngineOptions) time.Time {
	if opts.Now != nil {
		return opts.Now()
	}
	return time.Now()
}

func loadSchedule(path string) map[string]time.Time {
	st := map[string]time.Time{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	for k, v := range st {
		st[k] = v.In(time.Local)
	}
	return st
}

// dueSchedules returns the keys (target paths) of scheduled targets whose cron
// schedule fired since their last run. A target that never ran is due.
func dueSchedules(cfg *config.Config, opts EngineOptions, home string) map[string]bool {
	targets := scheduledTargets(cfg)
	if len(targets) == 0 {
		return nil
	}
	st := loadSchedule(scheduleStatePath(opts, home))
	now := scheduleNow(opts)
	due := map[string]bool{}
	for _, t := range targets {
		s, err := cron.Parse(t.Schedule)
		if err != nil {
			continue
		}
		if s.Due(st[t.Path], now) {
			due[t.Path] = true
		}
	}
	return due
}

// markSchedules records that the given scheduled targets were just evaluated.
// Best effort: a state that cannot be written only means they run again.
func markSchedules(opts EngineOptions, home string, keys map[string]bool) {
	if len(keys) == 0 {
		return
	}
	path := scheduleStatePath(opts, home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	st := loadSchedule(path)
	now := scheduleNow(opts)
	for k := range keys {
		st[k] = now
	}
	if b, err := json.Marshal(st); err == nil {
		_ = os.WriteFile(path, b, 0o644)
	}
}

func allScheduledKeys(cfg *config.Config) map[string]bool {
	keys := map[string]bool{}
	for _, t := range scheduledTargets(cfg) {
		keys[t.Path] = true
	}
	return keys
}
