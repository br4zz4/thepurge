package docker

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

const trimTimeout = 10 * time.Minute

// Trimmer returns unused blocks of a docker VM disk to the host.
type Trimmer interface {
	// Trim reports whether a trim ran. A host without a running Colima VM is
	// not an error: it returns false with a nil error.
	Trim(ctx context.Context) (bool, error)
}

// Colima trims the disk of the running Colima VM. Bin defaults to "colima".
type Colima struct {
	Bin string
}

func NewColima() *Colima { return &Colima{Bin: "colima"} }

func (c *Colima) bin() string {
	name := c.Bin
	if name == "" {
		name = "colima"
	}
	if strings.Contains(name, "/") {
		return name
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, dir := range ExtraPaths {
		p := dir + "/" + name
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func (c *Colima) command(ctx context.Context, bin string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("PATH")+":"+strings.Join(ExtraPaths, ":"))
	return cmd
}

// Trim runs fstrim inside the VM, which makes the sparse disk file on the host
// shrink. It needs the VM running and does not stop any container.
func (c *Colima) Trim(ctx context.Context) (bool, error) {
	bin := c.bin()
	if bin == "" {
		return false, nil
	}
	statusCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if err := c.command(statusCtx, bin, "status").Run(); err != nil {
		return false, nil
	}
	trimCtx, cancel := context.WithTimeout(ctx, trimTimeout)
	defer cancel()
	out, err := c.command(trimCtx, bin, "ssh", "--", "sudo", "fstrim", "-av").CombinedOutput()
	if err != nil {
		return false, &trimError{err: err, out: strings.TrimSpace(string(out))}
	}
	return true, nil
}

type trimError struct {
	err error
	out string
}

func (e *trimError) Error() string { return e.err.Error() + ": " + e.out }
func (e *trimError) Unwrap() error { return e.err }
