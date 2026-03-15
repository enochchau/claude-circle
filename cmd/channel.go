package cmd

import (
	"fmt"
	"os"

	"github.com/enochchau/claude-circle/db"
	"github.com/spf13/cobra"
)

var channelCmd = &cobra.Command{
	Use:   "channel",
	Short: "Manage channels",
}

var channelCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create a new channel",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		channelName := args[0]
		callerName, _ := cmd.Flags().GetString("name")
		sessionID, _ := cmd.Flags().GetString("session-id")

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		if err := d.CreateChannel(channelName, callerName); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		// Creator automatically joins as owner.
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error getting working directory:", err)
			os.Exit(1)
		}
		if err := d.Join(channelName, callerName, sessionID, "owner", 100, cwd, ""); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		fmt.Printf("Channel #%s created\n", channelName)
	},
}

var channelListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all channels",
	Run: func(cmd *cobra.Command, args []string) {
		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		channels, err := d.ListChannels()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		if len(channels) == 0 {
			fmt.Println("No channels")
			return
		}

		for _, ch := range channels {
			members, err := d.GetMembers(ch.Name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Printf("#%-20s creator=%-15s members=%d\n", ch.Name, ch.CreatedBy, len(members))
		}
	},
}

func init() {
	channelCreateCmd.Flags().String("name", "", "Caller's instance name (required)")
	channelCreateCmd.MarkFlagRequired("name")
	channelCreateCmd.Flags().String("session-id", "cli", "Session ID")

	channelCmd.AddCommand(channelCreateCmd)
	channelCmd.AddCommand(channelListCmd)
	rootCmd.AddCommand(channelCmd)
}
