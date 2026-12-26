package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCfg(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadReadsUnusedVolumesAndNewMinAgeKey(t *testing.T) {
	// arrange
	p := writeCfg(t, "docker:\n  enabled: true\n  unused_volumes: true\n  unused_min_age_hours: 12\n")

	// act
	cfg, err := Load(p)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Docker.UnusedVolumes || cfg.Docker.UnusedMinAgeHours != 12 {
		t.Errorf("Docker = %+v", cfg.Docker)
	}
}

func TestLoadFoldsLegacyImagesMinAgeKey(t *testing.T) {
	// arrange
	p := writeCfg(t, "docker:\n  unused_images_min_age_hours: 72\n")

	// act
	cfg, err := Load(p)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Docker.UnusedMinAgeHours != 72 {
		t.Errorf("UnusedMinAgeHours = %d, want 72", cfg.Docker.UnusedMinAgeHours)
	}
	if cfg.Docker.LegacyUnusedImagesMinAgeHours != 0 {
		t.Errorf("legacy field = %d, want cleared", cfg.Docker.LegacyUnusedImagesMinAgeHours)
	}
}

func TestLoadNewMinAgeKeyWinsOverLegacy(t *testing.T) {
	// arrange
	p := writeCfg(t, "docker:\n  unused_min_age_hours: 10\n  unused_images_min_age_hours: 72\n")

	// act
	cfg, err := Load(p)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Docker.UnusedMinAgeHours != 10 {
		t.Errorf("UnusedMinAgeHours = %d, want 10", cfg.Docker.UnusedMinAgeHours)
	}
}

func TestValidateRejectsNegativeUnusedMinAge(t *testing.T) {
	// arrange
	cfg := &Config{Docker: Docker{UnusedMinAgeHours: -1}}

	// act
	err := Validate(cfg)

	// assert
	if err == nil || !strings.Contains(err.Error(), "unused_min_age_hours") {
		t.Errorf("err = %v, want negative min age rejection", err)
	}
}
