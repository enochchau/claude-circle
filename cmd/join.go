package cmd

import (
	"fmt"
	"os"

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

		if cwd == "" {
			var err error
			cwd, err = os.Getwd()
			if err != nil {
				fatal(err)
			}
		}

		d := openDB()
		defer d.Close()

		if err := d.Join(channel, name, sessionID, role, priority, cwd, task); err != nil {
			fatal(err)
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
