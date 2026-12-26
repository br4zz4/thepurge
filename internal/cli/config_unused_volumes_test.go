package cli

import (
	"os"
	"strings"
	"testing"
)

func TestConfigGetSetUnusedVolumes(t *testing.T) {
	// arrange
	p := writeCfgFile(t, baseCfgYAML)

	// act
	setCode, _, setErr := runCLI("config", "set", "docker.unused_volumes", "true")
	getCode, getOut, _ := runCLI("config", "get", "docker.unused_volumes")
	data, _ := os.ReadFile(p)

	// assert
	if setCode != 0 {
		t.Fatalf("set exit = %d, err=%s", setCode, setErr)
	}
	if getCode != 0 || strings.TrimSpace(getOut) != "docker.unused_volumes: true" {
		t.Errorf("get = %q (code %d)", getOut, getCode)
	}
	if !strings.Contains(string(data), "unused_volumes: true") {
		t.Errorf("not persisted:\n%s", data)
	}
}

func TestConfigGetUnusedVolumesDefaultsToFalse(t *testing.T) {
	// arrange
	writeCfgFile(t, baseCfgYAML)

	// act
	code, out, _ := runCLI("config", "get", "docker.unused_volumes")

	// assert
	if code != 0 || strings.TrimSpace(out) != "docker.unused_volumes: false" {
		t.Errorf("get = %q (code %d)", out, code)
	}
}

func TestConfigSetGetNewUnusedMinAgeKey(t *testing.T) {
	// arrange
	p := writeCfgFile(t, baseCfgYAML)

	// act
	setCode, _, setErr := runCLI("config", "set", "docker.unused_min_age_hours", "24")
	getCode, getOut, _ := runCLI("config", "get", "docker.unused_min_age_hours")
	data, _ := os.ReadFile(p)

	// assert
	if setCode != 0 {
		t.Fatalf("set exit = %d, err=%s", setCode, setErr)
	}
	if getCode != 0 || strings.TrimSpace(getOut) != "docker.unused_min_age_hours: 24" {
		t.Errorf("get = %q (code %d)", getOut, getCode)
	}
	if !strings.Contains(string(data), "unused_min_age_hours: 24") {
		t.Errorf("not persisted:\n%s", data)
	}
}

func TestConfigLegacyAliasReadsAndWritesSameValue(t *testing.T) {
	// arrange
	writeCfgFile(t, baseCfgYAML+"docker:\n  unused_min_age_hours: 30\n")

	// act
	aliasCode, aliasOut, _ := runCLI("config", "get", "docker.unused_images_min_age_hours")
	setCode, _, _ := runCLI("config", "set", "docker.unused_images_min_age_hours", "40")
	_, newOut, _ := runCLI("config", "get", "docker.unused_min_age_hours")

	// assert
	if aliasCode != 0 || !strings.HasSuffix(strings.TrimSpace(aliasOut), ": 30") {
		t.Errorf("alias get = %q (code %d)", aliasOut, aliasCode)
	}
	if setCode != 0 || !strings.HasSuffix(strings.TrimSpace(newOut), ": 40") {
		t.Errorf("after alias set, new key = %q (code %d)", newOut, setCode)
	}
}

func TestConfigGetReadsLegacyKeyFromFile(t *testing.T) {
	// arrange
	writeCfgFile(t, baseCfgYAML+"docker:\n  unused_images_min_age_hours: 72\n")

	// act
	code, out, _ := runCLI("config", "get", "docker.unused_min_age_hours")

	// assert
	if code != 0 || !strings.HasSuffix(strings.TrimSpace(out), ": 72") {
		t.Errorf("get = %q (code %d)", out, code)
	}
}

func TestConfigSetNewUnusedMinAgeRejectsNegative(t *testing.T) {
	// arrange
	writeCfgFile(t, baseCfgYAML)

	// act
	code, _, errOut := runCLI("config", "set", "docker.unused_min_age_hours", "-3")

	// assert
	if code == 0 {
		t.Fatal("negative value must be rejected")
	}
	if !strings.Contains(errOut, "unused_min_age_hours") {
		t.Errorf("stderr = %q", errOut)
	}
}
