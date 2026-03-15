package cmd

import (
	"fmt"
	"os"

	"github.com/enochchau/claude-circle/db"
	"github.com/spf13/cobra"
)

var membersCmd = &cobra.Command{
	Use:   "members",
	Short: "List channel members",
	Run: func(cmd *cobra.Command, args []string) {
		channel, _ := cmd.Flags().GetString("channel")

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		members, err := d.GetMembers(channel)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		if len(members) == 0 {
			fmt.Println("No members")
			return
		}

		for _, m := range members {
			task := m.Task
			if task == "" {
				task = "-"
			}
			fmt.Printf("%-20s role=%-10s priority=%-5d task=%s\n", m.InstanceName, m.Role, m.Priority, task)
		}
	},
}

func init() {
	membersCmd.Flags().String("channel", "", "Channel name (required)")
	membersCmd.MarkFlagRequired("channel")

	rootCmd.AddCommand(membersCmd)
}
