package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloverworks-hq/rumpty-cli/internal/config"
	rumptyssh "github.com/cloverworks-hq/rumpty-cli/internal/ssh"
)

func TestPortForward_usageErrors(t *testing.T) {
	login := []string{"--token", "tok", "--ws", "acme"}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no arguments", login, "need a VM and at least one <local>:<remote>"},
		{"VM only", append([]string{"my-vm"}, login...), "need a VM and at least one <local>:<remote>"},
		{"bad mapping", append([]string{"my-vm", "5432"}, login...), `invalid port mapping "5432"`},
		{"same local port twice", append([]string{"my-vm", "80:80", "80:81"}, login...), "local port 80 is used twice"},
		{"not logged in", []string{"my-vm", "5432:5432"}, "missing rumpty login"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runCLI(t, append([]string{"port-forward"}, tt.args...)...)
			require.ErrorContains(t, err, tt.want)
			assert.True(t, config.IsUsageError(err), err)
		})
	}
}

func TestPortForward_flags(t *testing.T) {
	cmd := findCommand(t, "port-forward")
	for _, f := range []struct{ name, short string }{
		{"identity", "i"},
		{"user", ""},
		{"ssh-debug", ""},
	} {
		flag := cmd.Flags().Lookup(f.name)
		require.NotNil(t, flag, f.name)
		assert.Equal(t, f.short, flag.Shorthand, f.name)
	}
}

func TestPortForward_helpExamplesParse(t *testing.T) {
	for _, ex := range parseHelpExamples(t, "port-forward") {
		t.Run(ex.line, func(t *testing.T) {
			require.GreaterOrEqual(t, len(ex.args), 2)
			assert.Equal(t, "my-vm", ex.args[0])
			_, err := rumptyssh.ParseForwards(ex.args[1:])
			require.NoError(t, err)
		})
	}
}
