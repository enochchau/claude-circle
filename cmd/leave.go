package cmd

import (
	"fmt"
	"os"

	"github.com/enochchau/claude-circle/db"
	"github.com/spf13/cobra"
)

var leaveCmd = &cobra.Command{
	Use:   "leave",
	Short: "Leave a channel",
	Run: func(cmd *cobra.Command, args []string) {
		channel, _ := cmd.Flags().GetString("channel")
		name, _ := cmd.Flags().GetString("name")

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		if err := d.Leave(channel, name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		fmt.Printf("%s left #%s\n", name, channel)
	},
}

var leaveAllCmd = &cobra.Command{
	Use:   "leave-all",
	Short: "Leave all channels",
	Run: func(cmd *cobra.Command, args []string) {
		name, _ := cmd.Flags().GetString("name")

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		if err := d.LeaveAll(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		fmt.Printf("%s left all channels\n", name)
	},
}

func init() {
	leaveCmd.Flags().String("channel", "", "Channel to leave (required)")
	leaveCmd.MarkFlagRequired("channel")
	leaveCmd.Flags().String("name", "", "Instance name (required)")
	leaveCmd.MarkFlagRequired("name")

	leaveAllCmd.Flags().String("name", "", "Instance name (required)")
	leaveAllCmd.MarkFlagRequired("name")

	rootCmd.AddCommand(leaveCmd)
	rootCmd.AddCommand(leaveAllCmd)
}
