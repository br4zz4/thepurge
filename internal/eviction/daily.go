package eviction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"br4zz4/thepurge/config"
)

const dailyInterval = 24 * time.Hour

func hasDaily(cfg *config.Config) bool {
	for _, list := range [][]config.Target{cfg.EvictionTargets.SafeCaches, cfg.EvictionTargets.Logs, cfg.EvictionTargets.VolatileApps} {
		for _, t := range list {
			if t.Daily {
				return true
			}
		}
	}
	return false
}

func dailyStatePath(opts EngineOptions, home string) string {
	if opts.DailyStatePath != "" {
		return opts.DailyStatePath
	}
	return filepath.Join(home, ".local", "state", "thepurge", "daily.json")
}

func dailyNow(opts EngineOptions) time.Time {
	if opts.Now != nil {
		return opts.Now()
	}
	return time.Now()
}

// dailyDue reports whether daily targets exist and the last daily run is at
// least 24h old (or never happened).
func dailyDue(cfg *config.Config, opts EngineOptions, home string) bool {
	if !hasDaily(cfg) {
		return false
	}
	var st struct {
		Last time.Time `json:"last"`
	}
	if b, err := os.ReadFile(dailyStatePath(opts, home)); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return dailyNow(opts).Sub(st.Last) >= dailyInterval
}

// markDaily records that daily targets were just evaluated. Best effort.
func markDaily(opts EngineOptions, home string) {
	path := dailyStatePath(opts, home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	b, err := json.Marshal(map[string]time.Time{"last": dailyNow(opts)})
	if err != nil {
		return
	}
	_ = os.WriteFile(path, b, 0o644)
}
