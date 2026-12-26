package config

import (
	"strings"
	"testing"
)

func TestColimaTrimEnabledDefaultsToTrue(t *testing.T) {
	// arrange
	d := Docker{}

	// act
	got := d.ColimaTrimEnabled()

	// assert
	if !got {
		t.Error("ColimaTrimEnabled() = false, want true when absent")
	}
}

func TestColimaTrimEnabledExplicitFalse(t *testing.T) {
	// arrange
	p := writeCfg(t, "docker:\n  enabled: true\n  colima_trim: false\n")

	// act
	cfg, err := Load(p)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Docker.ColimaTrimEnabled() {
		t.Error("ColimaTrimEnabled() = true, want false")
	}
}

func TestColimaTrimEnabledExplicitTrue(t *testing.T) {
	// arrange
	p := writeCfg(t, "docker:\n  colima_trim: true\n")

	// act
	cfg, err := Load(p)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Docker.ColimaTrimEnabled() {
		t.Error("ColimaTrimEnabled() = false, want true")
	}
}

func TestColimaTrimMarshalRoundTrip(t *testing.T) {
	// arrange
	off := false
	cfg := &Config{
		Storage: Storage{ThresholdType: "percent", ThresholdValue: 15, Volume: "/"},
		Docker:  Docker{ColimaTrim: &off},
	}
	data, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := writeCfg(t, string(data))

	// act
	loaded, err := Load(p)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "colima_trim: false") {
		t.Errorf("marshaled config missing colima_trim: false:\n%s", data)
	}
	if loaded.Docker.ColimaTrimEnabled() {
		t.Error("round-trip lost colima_trim: false")
	}
}

func TestColimaTrimAbsentIsOmittedOnMarshal(t *testing.T) {
	// arrange
	cfg := &Config{Storage: Storage{ThresholdType: "percent", ThresholdValue: 15, Volume: "/"}}

	// act
	data, err := Marshal(cfg)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "colima_trim") {
		t.Errorf("colima_trim must be omitted when unset:\n%s", data)
	}
}
