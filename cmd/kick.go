package cmd

import (
	"fmt"
	"os"

	"github.com/enochchau/claude-circle/db"
	"github.com/spf13/cobra"
)

var kickCmd = &cobra.Command{
	Use:   "kick",
	Short: "Kick a member from a channel",
	Run: func(cmd *cobra.Command, args []string) {
		channel, _ := cmd.Flags().GetString("channel")
		callerName, _ := cmd.Flags().GetString("name")
		targetName, _ := cmd.Flags().GetString("target")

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
			fmt.Fprintf(os.Stderr, "%s does not have permission to kick (role: %s)\n", callerName, caller.Role)
			os.Exit(1)
		}

		if caller.Priority <= target.Priority {
			fmt.Fprintf(os.Stderr, "%s (priority %d) cannot kick %s (priority %d): insufficient priority\n",
				callerName, caller.Priority, targetName, target.Priority)
			os.Exit(1)
		}

		if err := d.Kick(channel, targetName); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		fmt.Printf("%s kicked from #%s\n", targetName, channel)
	},
}

func init() {
	kickCmd.Flags().String("channel", "", "Channel name (required)")
	kickCmd.MarkFlagRequired("channel")
	kickCmd.Flags().String("name", "", "Caller instance name (required)")
	kickCmd.MarkFlagRequired("name")
	kickCmd.Flags().String("target", "", "Target instance name (required)")
	kickCmd.MarkFlagRequired("target")

	rootCmd.AddCommand(kickCmd)
}
