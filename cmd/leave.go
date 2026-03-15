package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var leaveCmd = &cobra.Command{
	Use:   "leave",
	Short: "Leave a channel",
	Run: func(cmd *cobra.Command, args []string) {
		channel, _ := cmd.Flags().GetString("channel")
		name, _ := cmd.Flags().GetString("name")

		d := openDB()
		defer d.Close()

		if err := d.Leave(channel, name); err != nil {
			fatal(err)
		}

		fmt.Printf("%s left #%s\n", name, channel)
	},
}

var leaveAllCmd = &cobra.Command{
	Use:   "leave-all",
	Short: "Leave all channels",
	Run: func(cmd *cobra.Command, args []string) {
		name, _ := cmd.Flags().GetString("name")

		d := openDB()
		defer d.Close()

		if err := d.LeaveAll(name); err != nil {
			fatal(err)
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
