package docker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const colimaScript = `#!/bin/sh
echo "$*" >> "$FAKE_COLIMA_LOG"
case "$1" in
  status)
    [ -n "$FAKE_COLIMA_STOPPED" ] && exit 1
    exit 0
    ;;
  ssh)
    if [ -n "$FAKE_SSH_FAIL" ]; then
      echo "fstrim: permission denied" >&2
      exit 1
    fi
    echo "/: 10 GiB trimmed"
    ;;
esac
`

func newColimaFake(t *testing.T) (*Colima, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "colima")
	if err := os.WriteFile(bin, []byte(colimaScript), 0o755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(dir, "calls.log")
	t.Setenv("FAKE_COLIMA_LOG", logFile)
	return &Colima{Bin: bin}, logFile
}

func TestColimaTrimStoppedVMDoesNotRunSSH(t *testing.T) {
	// arrange
	c, logFile := newColimaFake(t)
	t.Setenv("FAKE_COLIMA_STOPPED", "1")

	// act
	ran, err := c.Trim(context.Background())

	// assert
	if err != nil || ran {
		t.Fatalf("Trim() = (%v, %v), want (false, nil)", ran, err)
	}
	calls := readCalls(t, logFile)
	if len(calls) != 1 || calls[0] != "status" {
		t.Errorf("calls = %v, want only [status]", calls)
	}
}

func TestColimaTrimRunningVMRunsFstrim(t *testing.T) {
	// arrange
	c, logFile := newColimaFake(t)

	// act
	ran, err := c.Trim(context.Background())

	// assert
	if err != nil || !ran {
		t.Fatalf("Trim() = (%v, %v), want (true, nil)", ran, err)
	}
	calls := readCalls(t, logFile)
	want := []string{"status", "ssh -- sudo fstrim -av"}
	if len(calls) != 2 || calls[0] != want[0] || calls[1] != want[1] {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestColimaTrimSSHFailureReturnsErrorWithOutput(t *testing.T) {
	// arrange
	c, _ := newColimaFake(t)
	t.Setenv("FAKE_SSH_FAIL", "1")

	// act
	ran, err := c.Trim(context.Background())

	// assert
	if ran {
		t.Error("ran = true, want false")
	}
	if err == nil || !strings.Contains(err.Error(), "fstrim: permission denied") {
		t.Errorf("err = %v, want it to contain the ssh output", err)
	}
}

func TestColimaTrimMissingBinaryIsNotAnError(t *testing.T) {
	// arrange
	c := &Colima{Bin: "colima-does-not-exist-xyz"}

	// act
	ran, err := c.Trim(context.Background())

	// assert
	if err != nil || ran {
		t.Fatalf("Trim() = (%v, %v), want (false, nil)", ran, err)
	}
}
