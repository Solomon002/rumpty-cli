//go:build !windows

package sync

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloverworks-hq/rumpty-cli/internal/app"
	"github.com/cloverworks-hq/rumpty-cli/internal/term"
)

// TestHelperProcess is not a test: the tests below start it as a separate
// process that only sleeps, standing in for a sync daemon or another program.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("RUMPTY_TEST_HELPER") != "1" {
		return
	}
	time.Sleep(time.Minute)
}

// startHelper starts a sleeping process and returns its pid. With daemon set,
// its command line has --daemon-run, as the real sync daemon's does.
func startHelper(t *testing.T, daemon bool) int {
	t.Helper()
	args := []string{"-test.run=^TestHelperProcess$"}
	if daemon {
		args = append(args, "--", "--daemon-run")
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], args...) //nolint:gosec // re-runs this test binary
	cmd.Env = append(os.Environ(), "RUMPTY_TEST_HELPER=1")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	go func() { _ = cmd.Wait() }() // reap it, so a stopped process does not linger
	return cmd.Process.Pid
}

// staleRecord saves a daemon record naming pid, as one left behind by a
// daemon that died without cleaning up.
func staleRecord(t *testing.T, pid int) *DaemonState {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	state := &DaemonState{
		ID:        daemonID("/tmp/photos", "backups", ""),
		PID:       pid,
		LocalPath: "/tmp/photos",
		Bucket:    "backups",
		Workspace: "acme",
		StartedAt: time.Now().UTC(),
	}
	require.NoError(t, writeState(state))
	return state
}

func TestIsSyncDaemon(t *testing.T) {
	assert.True(t, isSyncDaemon(startHelper(t, true)))
	assert.False(t, isSyncDaemon(startHelper(t, false)))
}

func TestStopDaemonsLeavesOtherPrograms(t *testing.T) {
	pid := startHelper(t, false)
	state := staleRecord(t, pid)
	var errOut bytes.Buffer
	rt := &app.Runtime{Streams: term.Streams{ErrOut: &errOut}}

	require.NoError(t, StopDaemons(rt, "", true))

	assert.True(t, processAlive(pid), "a program that is not a sync daemon was stopped")
	assert.Contains(t, errOut.String(), "Cleaned up stale sync daemon entry")
	_, err := readState(state.ID)
	assert.Error(t, err, "the stale record should be removed")
}

func TestStopDaemonsStopsDaemon(t *testing.T) {
	pid := startHelper(t, true)
	staleRecord(t, pid)
	var errOut bytes.Buffer
	rt := &app.Runtime{Streams: term.Streams{ErrOut: &errOut}}

	require.NoError(t, StopDaemons(rt, "", true))

	assert.False(t, processAlive(pid))
	assert.Contains(t, errOut.String(), "Stopped sync daemon")
}

func TestStatusDaemonsShowsOtherProgramAsStopped(t *testing.T) {
	staleRecord(t, startHelper(t, false))
	var out bytes.Buffer
	rt := &app.Runtime{Streams: term.Streams{Out: &out}}

	require.NoError(t, StatusDaemons(rt, term.OutputTable))

	assert.Contains(t, out.String(), "stopped")
	assert.NotContains(t, out.String(), "running")
}

func TestStatusDaemonsShowsDaemonAsRunning(t *testing.T) {
	staleRecord(t, startHelper(t, true))
	var out bytes.Buffer
	rt := &app.Runtime{Streams: term.Streams{Out: &out}}

	require.NoError(t, StatusDaemons(rt, term.OutputTable))

	assert.Contains(t, out.String(), "running")
}
