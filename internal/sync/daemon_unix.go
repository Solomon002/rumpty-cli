//go:build !windows

package sync

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func applyDetachAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func terminateProcess(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}

func killProcess(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}

// isSyncDaemon reports whether the process is a sync daemon, by the
// --daemon-run flag the daemon is started with. When its command line cannot
// be read it answers true, as processAlive alone would.
func isSyncDaemon(pid int) bool {
	args, ok := processArgs(pid)
	if !ok {
		return true
	}
	return slices.Contains(args, daemonRunFlag)
}

// processArgs returns the process's command line, from /proc where there is
// one (Linux) and from ps elsewhere (macOS).
func processArgs(pid int) ([]string, bool) {
	if data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline"); err == nil {
		return strings.Split(strings.TrimRight(string(data), "\x00"), "\x00"), true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "args=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec // fixed command; the only variable part is a pid
	if err != nil {
		return nil, false
	}
	return strings.Fields(string(out)), true
}
