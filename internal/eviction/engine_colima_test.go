package eviction

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"br4zz4/thepurge/config"
)

type fakeTrimmer struct {
	calls int
	ran   bool
	err   error
}

func (f *fakeTrimmer) Trim(context.Context) (bool, error) {
	f.calls++
	return f.ran, f.err
}

func boolPtr(b bool) *bool { return &b }

func TestColimaTrimApplyCallsOnceAndRecords(t *testing.T) {
	// arrange
	home, _ := dockerHome(t)
	ft := &fakeTrimmer{ran: true}
	cfg := dockerCfg(config.Docker{Enabled: true, DanglingImages: true, BuilderCache: true})
	opts := EngineOptions{Apply: true, HomeDir: home, DiskUsage: fakeDiskUsage(90, 1000), Docker: newFakeDocker(), Colima: ft}

	// act
	res, err := Run(cfg, opts)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if ft.calls != 1 {
		t.Errorf("Trim calls = %d, want 1", ft.calls)
	}
	if !slices.Contains(res.Docker.Prunes, "colima fstrim") {
		t.Errorf("Prunes = %v, want it to contain colima fstrim", res.Docker.Prunes)
	}
}

func TestColimaTrimDryRunNeverCalls(t *testing.T) {
	// arrange
	home, _ := dockerHome(t)
	ft := &fakeTrimmer{ran: true}
	cfg := dockerCfg(config.Docker{Enabled: true, DanglingImages: true, BuilderCache: true})
	opts := EngineOptions{Apply: false, HomeDir: home, DiskUsage: fakeDiskUsage(90, 1000), Docker: newFakeDocker(), Colima: ft}

	// act
	res, err := Run(cfg, opts)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if ft.calls != 0 {
		t.Errorf("Trim calls = %d, want 0 in dry-run", ft.calls)
	}
	if slices.Contains(res.Docker.Prunes, "colima fstrim") {
		t.Errorf("Prunes = %v, must not contain colima fstrim", res.Docker.Prunes)
	}
}

func TestColimaTrimDisabledInConfigNeverCalls(t *testing.T) {
	// arrange
	home, _ := dockerHome(t)
	ft := &fakeTrimmer{ran: true}
	cfg := dockerCfg(config.Docker{Enabled: true, DanglingImages: true, BuilderCache: true, ColimaTrim: boolPtr(false)})
	opts := EngineOptions{Apply: true, HomeDir: home, DiskUsage: fakeDiskUsage(90, 1000), Docker: newFakeDocker(), Colima: ft}

	// act
	res, err := Run(cfg, opts)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if ft.calls != 0 {
		t.Errorf("Trim calls = %d, want 0 with colima_trim false", ft.calls)
	}
	if slices.Contains(res.Docker.Prunes, "colima fstrim") {
		t.Errorf("Prunes = %v, must not contain colima fstrim", res.Docker.Prunes)
	}
}

func TestColimaTrimErrorGoesToErrors(t *testing.T) {
	// arrange
	home, _ := dockerHome(t)
	ft := &fakeTrimmer{err: errors.New("ssh exploded")}
	cfg := dockerCfg(config.Docker{Enabled: true, DanglingImages: true, BuilderCache: true})
	opts := EngineOptions{Apply: true, HomeDir: home, DiskUsage: fakeDiskUsage(90, 1000), Docker: newFakeDocker(), Colima: ft}

	// act
	res, err := Run(cfg, opts)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Docker.Errors) != 1 || !strings.Contains(res.Docker.Errors[0], "colima fstrim failed") || !strings.Contains(res.Docker.Errors[0], "ssh exploded") {
		t.Errorf("Errors = %v, want one colima fstrim failed entry", res.Docker.Errors)
	}
	if slices.Contains(res.Docker.Prunes, "colima fstrim") {
		t.Errorf("Prunes = %v, must not contain colima fstrim on error", res.Docker.Prunes)
	}
}

func TestColimaTrimNotRanRecordsNothing(t *testing.T) {
	// arrange
	home, _ := dockerHome(t)
	ft := &fakeTrimmer{ran: false}
	cfg := dockerCfg(config.Docker{Enabled: true, DanglingImages: true, BuilderCache: true})
	opts := EngineOptions{Apply: true, HomeDir: home, DiskUsage: fakeDiskUsage(90, 1000), Docker: newFakeDocker(), Colima: ft}

	// act
	res, err := Run(cfg, opts)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if ft.calls != 1 {
		t.Errorf("Trim calls = %d, want 1", ft.calls)
	}
	if slices.Contains(res.Docker.Prunes, "colima fstrim") || len(res.Docker.Errors) != 0 {
		t.Errorf("Prunes = %v Errors = %v, want nothing recorded", res.Docker.Prunes, res.Docker.Errors)
	}
}

func TestColimaTrimDockerDisabledNeverCalls(t *testing.T) {
	// arrange
	home, _ := dockerHome(t)
	ft := &fakeTrimmer{ran: true}
	cfg := dockerCfg(config.Docker{Enabled: false, DanglingImages: true, BuilderCache: true})
	opts := EngineOptions{Apply: true, HomeDir: home, DiskUsage: fakeDiskUsage(90, 1000), Docker: newFakeDocker(), Colima: ft}

	// act
	_, err := Run(cfg, opts)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if ft.calls != 0 {
		t.Errorf("Trim calls = %d, want 0 when docker is disabled", ft.calls)
	}
}
