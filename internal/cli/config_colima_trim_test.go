package cli

import (
	"os"
	"strings"
	"testing"
)

func TestConfigGetColimaTrimDefaultsToTrue(t *testing.T) {
	// arrange
	writeCfgFile(t, baseCfgYAML)

	// act
	code, out, _ := runCLI("config", "get", "docker.colima_trim")

	// assert
	if code != 0 || strings.TrimSpace(out) != "docker.colima_trim: true" {
		t.Errorf("get = %q (code %d)", out, code)
	}
}

func TestConfigSetColimaTrimFalsePersists(t *testing.T) {
	// arrange
	p := writeCfgFile(t, baseCfgYAML)

	// act
	setCode, _, setErr := runCLI("config", "set", "docker.colima_trim", "false")
	getCode, getOut, _ := runCLI("config", "get", "docker.colima_trim")
	data, _ := os.ReadFile(p)

	// assert
	if setCode != 0 {
		t.Fatalf("set exit = %d, err=%s", setCode, setErr)
	}
	if getCode != 0 || strings.TrimSpace(getOut) != "docker.colima_trim: false" {
		t.Errorf("get = %q (code %d)", getOut, getCode)
	}
	if !strings.Contains(string(data), "colima_trim: false") {
		t.Errorf("not persisted:\n%s", data)
	}
}
