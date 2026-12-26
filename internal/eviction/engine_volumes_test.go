package eviction

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"br4zz4/thepurge/config"
	"br4zz4/thepurge/internal/docker"
)

func newVolumesEnv(t *testing.T, d config.Docker) *unusedEnv {
	t.Helper()
	e := newUnusedEnv(t, d)
	e.cfg.Docker.UnusedImages = false
	e.cfg.Docker.UnusedVolumes = true
	e.fd.volumes = []docker.Volume{
		{Name: "idlevol", Size: 700},
		{Name: "busyvol", Size: 900, InUse: true},
	}
	return e
}

func TestUnusedVolumesFirstPassRemovesNothing(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})

	// act
	res := e.run(t, true, 90, unusedT0)

	// assert
	if len(e.fd.volRemoved) != 0 {
		t.Errorf("volRemoved = %v, want none on first observation", e.fd.volRemoved)
	}
	if len(res.Docker.UnusedVolumes) != 0 {
		t.Errorf("UnusedVolumes = %v", res.Docker.UnusedVolumes)
	}
}

func TestUnusedVolumesRemovedAfterMinAgeOnly(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})
	e.run(t, true, 90, unusedT0)

	// act
	e.run(t, true, 90, unusedT0.Add(47*time.Hour))
	before := len(e.fd.volRemoved)
	res := e.run(t, true, 90, unusedT0.Add(49*time.Hour))

	// assert
	if before != 0 {
		t.Errorf("removed before min age: %v", e.fd.volRemoved)
	}
	if !slices.Equal(e.fd.volRemoved, []string{"idlevol"}) {
		t.Errorf("volRemoved = %v, want [idlevol]", e.fd.volRemoved)
	}
	if !slices.Equal(res.Docker.Prunes, []string{"volume rm idlevol"}) {
		t.Errorf("Prunes = %v", res.Docker.Prunes)
	}
	if res.Docker.FreedBytes != 700 {
		t.Errorf("FreedBytes = %d, want 700", res.Docker.FreedBytes)
	}
}

func TestUnusedVolumesInUseNeverRemoved(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})
	e.run(t, true, 90, unusedT0)

	// act
	e.run(t, true, 90, unusedT0.Add(500*time.Hour))

	// assert
	if slices.Contains(e.fd.volRemoved, "busyvol") {
		t.Errorf("in-use volume removed: %v", e.fd.volRemoved)
	}
}

func TestUnusedVolumesUsedRecentlyIsKept(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})
	e.run(t, true, 90, unusedT0)
	e.fd.volumes[0].InUse = true
	e.run(t, true, 90, unusedT0.Add(40*time.Hour))
	e.fd.volumes[0].InUse = false

	// act
	e.run(t, true, 90, unusedT0.Add(60*time.Hour))

	// assert
	if len(e.fd.volRemoved) != 0 {
		t.Errorf("volume used 20h before must be kept; removed = %v", e.fd.volRemoved)
	}
}

func TestUnusedVolumesDisabledNeverTouchesVolumes(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{DanglingImages: true})
	e.cfg.Docker.UnusedVolumes = false

	// act
	e.run(t, true, 90, unusedT0)
	e.run(t, true, 90, unusedT0.Add(100*time.Hour))

	// assert
	if len(e.fd.volRemoved) != 0 {
		t.Errorf("volRemoved = %v, want none", e.fd.volRemoved)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(e.state), "docker-volumes.json")); !os.IsNotExist(err) {
		t.Errorf("volume state must not be written; stat err = %v", err)
	}
}

func TestUnusedVolumesDockerDisabledNeverTouchesVolumes(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})
	e.cfg.Docker.Enabled = false

	// act
	e.run(t, true, 90, unusedT0)
	e.run(t, true, 90, unusedT0.Add(100*time.Hour))

	// assert
	if len(e.fd.volRemoved) != 0 {
		t.Errorf("volRemoved = %v, want none", e.fd.volRemoved)
	}
}

func TestUnusedVolumesAboveThresholdObservesButNeverRemoves(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})
	e.run(t, true, 500, unusedT0)

	// act
	e.run(t, true, 500, unusedT0.Add(100*time.Hour))
	above := len(e.fd.volRemoved)
	e.run(t, true, 90, unusedT0.Add(101*time.Hour))

	// assert
	if above != 0 {
		t.Errorf("above threshold removed %v", e.fd.volRemoved)
	}
	if !slices.Equal(e.fd.volRemoved, []string{"idlevol"}) {
		t.Errorf("baseline from above-threshold pass should make volume stale; removed = %v", e.fd.volRemoved)
	}
}

func TestUnusedVolumesRemoveFailureGoesToErrors(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})
	e.fd.volumes = append(e.fd.volumes, docker.Volume{Name: "idle2", Size: 40})
	e.fd.volRmErr = map[string]error{"idlevol": errors.New("volume is in use")}
	e.run(t, true, 90, unusedT0)

	// act
	res := e.run(t, true, 90, unusedT0.Add(49*time.Hour))

	// assert
	if len(res.Docker.Errors) != 1 || !strings.Contains(res.Docker.Errors[0], "in use") || !strings.Contains(res.Docker.Errors[0], "idlevol") {
		t.Errorf("Errors = %v", res.Docker.Errors)
	}
	if !slices.Equal(res.Docker.Prunes, []string{"volume rm idle2"}) {
		t.Errorf("Prunes = %v, want only the successful removal", res.Docker.Prunes)
	}
	if res.Docker.FreedBytes != 40 {
		t.Errorf("FreedBytes = %d, want 40", res.Docker.FreedBytes)
	}
}

func TestUnusedVolumesDryRunListsAndSumsSizes(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{BuilderCache: true})
	e.run(t, false, 90, unusedT0)

	// act
	res := e.run(t, false, 90, unusedT0.Add(49*time.Hour))

	// assert
	if !slices.Equal(res.Docker.UnusedVolumes, []string{"idlevol"}) {
		t.Errorf("UnusedVolumes = %v", res.Docker.UnusedVolumes)
	}
	if res.Docker.VolumesBytes != 700 || res.Docker.BuildCacheBytes != 200 || res.Docker.ReclaimableBytes != 900 {
		t.Errorf("Volumes/BuildCache/Reclaimable = %d/%d/%d, want 700/200/900", res.Docker.VolumesBytes, res.Docker.BuildCacheBytes, res.Docker.ReclaimableBytes)
	}
	if len(e.fd.volRemoved) != 0 {
		t.Errorf("dry-run must not remove; volRemoved = %v", e.fd.volRemoved)
	}
}

func TestUnusedVolumesDoNotTouchImagesWhenImagesDisabled(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})

	// act
	e.run(t, true, 90, unusedT0)
	e.run(t, true, 90, unusedT0.Add(100*time.Hour))

	// assert
	if e.fd.imagesCalls != 0 || len(e.fd.removed) != 0 {
		t.Errorf("imagesCalls = %d removed = %v, want none", e.fd.imagesCalls, e.fd.removed)
	}
}

func TestUnusedVolumesAndImagesShareMinAge(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{UnusedMinAgeHours: 6})
	e.cfg.Docker.UnusedImages = true
	e.run(t, true, 90, unusedT0)

	// act
	e.run(t, true, 90, unusedT0.Add(5*time.Hour))
	beforeImg, beforeVol := len(e.fd.removed), len(e.fd.volRemoved)
	e.run(t, true, 90, unusedT0.Add(7*time.Hour))

	// assert
	if beforeImg != 0 || beforeVol != 0 {
		t.Errorf("removed before 6h: images %v volumes %v", e.fd.removed, e.fd.volRemoved)
	}
	if !slices.Equal(e.fd.removed, []string{"sha256:idle"}) || !slices.Equal(e.fd.volRemoved, []string{"idlevol"}) {
		t.Errorf("after 7h images = %v volumes = %v", e.fd.removed, e.fd.volRemoved)
	}
}

func TestUnusedVolumesStateFileBesideImagesState(t *testing.T) {
	// arrange
	e := newVolumesEnv(t, config.Docker{})

	// act
	e.run(t, false, 90, unusedT0)

	// assert
	if _, err := os.Stat(filepath.Join(filepath.Dir(e.state), "docker-volumes.json")); err != nil {
		t.Errorf("volume state file missing: %v", err)
	}
}
