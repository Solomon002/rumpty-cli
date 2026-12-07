package commands

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/cloverworks-hq/rumpty-cli/internal/app"
	"github.com/cloverworks-hq/rumpty-cli/internal/config"
	"github.com/cloverworks-hq/rumpty-cli/internal/ssh"
)

func newPortForwardCmd(rt *app.Runtime) *cobra.Command {
	var guestUser string
	var identityFile string
	var sshDebug bool

	cmd := &cobra.Command{
		Use:   "port-forward <vm> <local>:<remote>...",
		Short: "Forward local ports to a VM",
		Long: `Forward ports on this computer to ports on a VM until you press Ctrl-C. Use it to reach a database or dev server that is not exposed publicly.

Each mapping is <local>:<remote>, such as 5432:5432. Give several to forward more than one port. Use <local>:<host>:<remote> to reach another host that the VM can see.

The local ports listen on 127.0.0.1 only, so other computers cannot use them.

Requires rumpty login, or $RUMPTY_API_KEY and a workspace ($RUMPTY_WORKSPACE or --ws).`,
		Example: `  rumpty port-forward my-vm 5432:5432 --ws acme
  rumpty port-forward my-vm 8080:80 5433:5432
  rumpty port-forward my-vm 8080:10.0.0.5:80 -i ~/.ssh/id_ed25519`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) >= 2 {
				return nil
			}
			return config.NewUsageError("need a VM and at least one <local>:<remote>, for example: rumpty port-forward my-vm 5432:5432")
		},
		ValidArgsFunction: completeVMNames(rt),
		RunE: func(cmd *cobra.Command, args []string) error {
			forwards, err := ssh.ParseForwards(args[1:])
			if err != nil {
				return config.NewUsageError("%v", err)
			}
			if err := rt.Config.ValidateForSSH(); err != nil {
				return config.NewUsageError("%v", err)
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return exitSSHIfNeeded(ssh.PortForward(ctx, rt, args[0], forwards, &ssh.Options{
				GuestUser:    guestUser,
				IdentityFile: identityFile,
				Debug:        sshDebug,
			}))
		},
	}

	cmd.Flags().StringVar(&guestUser, "user", "", "Guest username on the VM")
	cmd.Flags().StringVarP(&identityFile, "identity", "i", "", "Private key for VM login")
	cmd.Flags().BoolVar(&sshDebug, "ssh-debug", false, "Enable verbose OpenSSH debugging")

	return cmd
}
