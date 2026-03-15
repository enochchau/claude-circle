package cmd

import (
	"fmt"
	"os"

	"github.com/enochchau/claude-circle/db"
	"github.com/spf13/cobra"
)

var joinCmd = &cobra.Command{
	Use:   "join",
	Short: "Join a channel",
	Run: func(cmd *cobra.Command, args []string) {
		channel, _ := cmd.Flags().GetString("channel")
		name, _ := cmd.Flags().GetString("name")
		role, _ := cmd.Flags().GetString("role")
		priority, _ := cmd.Flags().GetInt("priority")
		sessionID, _ := cmd.Flags().GetString("session-id")
		cwd, _ := cmd.Flags().GetString("cwd")
		task, _ := cmd.Flags().GetString("task")

		// Default cwd to current working directory
		if cwd == "" {
			var wdErr error
			cwd, wdErr = os.Getwd()
			if wdErr != nil {
				fmt.Fprintln(os.Stderr, "Error getting working directory:", wdErr)
				os.Exit(1)
			}
		}

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		if err := d.Join(channel, name, sessionID, role, priority, cwd, task); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		fmt.Printf("%s joined #%s as %s\n", name, channel, role)
	},
}

func init() {
	joinCmd.Flags().String("channel", "", "Channel to join (required)")
	joinCmd.MarkFlagRequired("channel")
	joinCmd.Flags().String("name", "", "Instance name (required)")
	joinCmd.MarkFlagRequired("name")
	joinCmd.Flags().String("role", "member", "Role (owner, moderator, member)")
	joinCmd.Flags().Int("priority", 10, "Priority")
	joinCmd.Flags().String("session-id", "cli", "Session ID")
	joinCmd.Flags().String("cwd", "", "Working directory")
	joinCmd.Flags().String("task", "", "Task description")

	rootCmd.AddCommand(joinCmd)
}
