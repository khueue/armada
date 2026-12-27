package cmd

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/khueue/armada/internal/proc"
	"github.com/khueue/armada/internal/version"
	"github.com/khueue/armada/internal/voyage"
	"github.com/khueue/armada/internal/web"
	"github.com/spf13/cobra"
)

var webCmd = &cobra.Command{
	Use:   "web",
	Short: "Serve the tree of voyages and agents as a web page, to this machine only",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := mainCheckout()
		if err != nil {
			return err
		}
		if err := voyage.NeedFleet(root); err != nil {
			return err
		}
		// What an action calls must not end by the Ctrl-C that ends the server.
		proc.Apart = true
		root, told, err := updatedRoot()
		if err != nil {
			return err
		}
		server, err := web.New(root, screenLoader(root, false, replaced()), screenActions(root, false).Actions)
		if err != nil {
			return err
		}
		server.Version = version.Short()
		ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		out := cmd.OutOrStdout()
		context.AfterFunc(ctx, func() {
			stop() // a second Ctrl-C ends the command at once
			if busy := server.Busy(); busy != "" {
				fmt.Fprintf(out, "\n%s The server ends when that is done.\n", busy)
			}
		})
		// What the update did is told here, once, and not on the page.
		switch line, err := told(); {
		case err != nil:
			fmt.Fprintf(cmd.ErrOrStderr(), "%v\n", err)
		case line != "":
			fmt.Fprintf(out, "%s\n`armada settings` goes through it with Claude.\n", line)
		}
		fmt.Fprintf(out, "The page: %s\nWhoever has the address can use it, on this machine. Ctrl-C ends the server.\n", server.URL())
		return server.Serve(ctx)
	},
}

func init() {
	rootCmd.AddCommand(webCmd)
}
