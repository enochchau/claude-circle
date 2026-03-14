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

		if callerName == targetName {
			fmt.Fprintln(os.Stderr, "you cannot kick yourself")
			os.Exit(1)
		}

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		if _, _, err := checkPermission(d, channel, callerName, targetName, "kick"); err != nil {
			fmt.Fprintln(os.Stderr, err)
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
