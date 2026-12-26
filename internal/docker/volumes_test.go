package docker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const volumesDockerScript = `#!/bin/sh
echo "$*" >> "$FAKE_DOCKER_LOG"
case "$1 $2" in
  "system df")
    printf '%b' "$FAKE_SYSTEM_DF"
    ;;
  "volume rm")
    if [ -n "$FAKE_VOL_RM_FAIL" ]; then
      echo "volume is in use" >&2
      exit 1
    fi
    ;;
esac
`

func newVolumesFake(t *testing.T) (*Client, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "docker")
	if err := os.WriteFile(bin, []byte(volumesDockerScript), 0o755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(dir, "calls.log")
	t.Setenv("FAKE_DOCKER_LOG", logFile)
	return &Client{Bin: bin}, logFile
}

func TestVolumesParsesNameSizeAndInUseByLinks(t *testing.T) {
	// arrange
	c, logFile := newVolumesFake(t)
	t.Setenv("FAKE_SYSTEM_DF", `{"Images":[],"Volumes":[{"Name":"data","Size":"1.5GB","Links":"2"},{"Name":"idle","Size":"20MB","Links":"0"}]}`)

	// act
	vols, err := c.Volumes(context.Background())

	// assert
	if err != nil {
		t.Fatalf("Volumes() error = %v", err)
	}
	if len(vols) != 2 {
		t.Fatalf("Volumes() = %+v, want 2", vols)
	}
	if vols[0] != (Volume{Name: "data", Size: 1_500_000_000, InUse: true}) {
		t.Errorf("vols[0] = %+v", vols[0])
	}
	if vols[1] != (Volume{Name: "idle", Size: 20_000_000, InUse: false}) {
		t.Errorf("vols[1] = %+v", vols[1])
	}
	log, _ := os.ReadFile(logFile)
	if !strings.Contains(string(log), "system df -v --format json") {
		t.Errorf("calls = %q, want system df -v --format json", log)
	}
}

func TestVolumesEmptyList(t *testing.T) {
	// arrange
	c, _ := newVolumesFake(t)
	t.Setenv("FAKE_SYSTEM_DF", `{"Volumes":[]}`)

	// act
	vols, err := c.Volumes(context.Background())

	// assert
	if err != nil || len(vols) != 0 {
		t.Errorf("Volumes() = %+v, %v; want empty, nil", vols, err)
	}
}

func TestVolumesInvalidJSONReturnsError(t *testing.T) {
	// arrange
	c, _ := newVolumesFake(t)
	t.Setenv("FAKE_SYSTEM_DF", "not json")

	// act
	_, err := c.Volumes(context.Background())

	// assert
	if err == nil {
		t.Fatal("want parse error")
	}
}

func TestRemoveVolumeRunsVolumeRmWithoutForce(t *testing.T) {
	// arrange
	c, logFile := newVolumesFake(t)

	// act
	err := c.RemoveVolume(context.Background(), "idle")

	// assert
	if err != nil {
		t.Fatalf("RemoveVolume() error = %v", err)
	}
	log, _ := os.ReadFile(logFile)
	if strings.TrimSpace(string(log)) != "volume rm idle" {
		t.Errorf("calls = %q, want exactly %q", log, "volume rm idle")
	}
}

func TestRemoveVolumeFailureReturnsError(t *testing.T) {
	// arrange
	c, _ := newVolumesFake(t)
	t.Setenv("FAKE_VOL_RM_FAIL", "1")

	// act
	err := c.RemoveVolume(context.Background(), "busy")

	// assert
	if err == nil || !strings.Contains(err.Error(), "in use") {
		t.Errorf("err = %v, want in-use failure", err)
	}
}

func TestObserveKeysFirstSeenGetsBaselineAndInUseRefreshes(t *testing.T) {
	// arrange
	store := UsageStore{Path: filepath.Join(t.TempDir(), "vols.json")}
	if _, err := store.ObserveKeys([]string{"a", "b"}, map[string]bool{}, t0); err != nil {
		t.Fatal(err)
	}
	later := t0.Add(10 * time.Hour)

	// act
	got, err := store.ObserveKeys([]string{"a", "b"}, map[string]bool{"a": true}, later)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !got["a"].Equal(later) {
		t.Errorf("in-use key last use = %v, want %v", got["a"], later)
	}
	if !got["b"].Equal(t0) {
		t.Errorf("idle key last use = %v, want %v", got["b"], t0)
	}
}

func TestObserveKeysDropsKeysThatNoLongerExist(t *testing.T) {
	// arrange
	store := UsageStore{Path: filepath.Join(t.TempDir(), "vols.json")}
	if _, err := store.ObserveKeys([]string{"a", "b"}, nil, t0); err != nil {
		t.Fatal(err)
	}

	// act
	got, err := store.ObserveKeys([]string{"a"}, nil, t0.Add(time.Hour))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["b"]; ok {
		t.Errorf("removed key must be dropped; got %v", got)
	}
}

func TestStaleVolumesReturnsOnlyIdleBeyondMinAge(t *testing.T) {
	// arrange
	vols := []Volume{{Name: "old"}, {Name: "fresh"}, {Name: "busy"}, {Name: "unseen"}}
	inUse := map[string]bool{"busy": true}
	now := t0.Add(50 * time.Hour)
	last := map[string]time.Time{
		"old":   t0,
		"fresh": now.Add(-time.Hour),
		"busy":  t0,
	}

	// act
	got := StaleVolumes(vols, inUse, last, now, 48*time.Hour)

	// assert
	if len(got) != 1 || got[0].Name != "old" {
		t.Errorf("StaleVolumes = %+v, want only old", got)
	}
}

func TestStaleVolumesBoundaryIsInclusive(t *testing.T) {
	// arrange
	vols := []Volume{{Name: "edge"}}
	now := t0.Add(48 * time.Hour)

	// act
	got := StaleVolumes(vols, nil, map[string]time.Time{"edge": t0}, now, 48*time.Hour)

	// assert
	if len(got) != 1 {
		t.Errorf("StaleVolumes = %+v, want edge included at exactly minAge", got)
	}
}
