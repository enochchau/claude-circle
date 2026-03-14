package cmd

import (
	"fmt"
	"os"

	"github.com/enochchau/claude-circle/db"
	"github.com/spf13/cobra"
)

var promoteCmd = &cobra.Command{
	Use:   "promote",
	Short: "Promote a member's role",
	Run: func(cmd *cobra.Command, args []string) {
		channel, _ := cmd.Flags().GetString("channel")
		callerName, _ := cmd.Flags().GetString("name")
		targetName, _ := cmd.Flags().GetString("target")
		role, _ := cmd.Flags().GetString("role")

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		// Permission check.
		caller, err := d.GetMember(channel, callerName)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if caller == nil {
			fmt.Fprintf(os.Stderr, "%s is not a member of #%s\n", callerName, channel)
			os.Exit(1)
		}

		target, err := d.GetMember(channel, targetName)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if target == nil {
			fmt.Fprintf(os.Stderr, "%s is not a member of #%s\n", targetName, channel)
			os.Exit(1)
		}

		if caller.Role != "owner" && caller.Role != "moderator" {
			fmt.Fprintf(os.Stderr, "%s does not have permission to promote (role: %s)\n", callerName, caller.Role)
			os.Exit(1)
		}

		if caller.Priority <= target.Priority {
			fmt.Fprintf(os.Stderr, "%s (priority %d) cannot promote %s (priority %d): insufficient priority\n",
				callerName, caller.Priority, targetName, target.Priority)
			os.Exit(1)
		}

		if err := d.Promote(channel, targetName, role); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		fmt.Printf("%s promoted to %s in #%s\n", targetName, role, channel)
	},
}

func init() {
	promoteCmd.Flags().String("channel", "", "Channel name (required)")
	promoteCmd.MarkFlagRequired("channel")
	promoteCmd.Flags().String("name", "", "Caller instance name (required)")
	promoteCmd.MarkFlagRequired("name")
	promoteCmd.Flags().String("target", "", "Target instance name (required)")
	promoteCmd.MarkFlagRequired("target")
	promoteCmd.Flags().String("role", "", "New role (required)")
	promoteCmd.MarkFlagRequired("role")

	rootCmd.AddCommand(promoteCmd)
}
