package cmd

import (
	"fmt"
	"os"

	"github.com/enochchau/claude-circle/db"
	"github.com/spf13/cobra"
)

var sendCmd = &cobra.Command{
	Use:   "send",
	Short: "Send a message to a channel",
	Run: func(cmd *cobra.Command, args []string) {
		channel, _ := cmd.Flags().GetString("channel")
		name, _ := cmd.Flags().GetString("name")
		body, _ := cmd.Flags().GetString("body")

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		// Validate channel exists.
		ch, err := d.GetChannel(channel)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if ch == nil {
			fmt.Fprintf(os.Stderr, "Error: channel #%s does not exist\n", channel)
			os.Exit(1)
		}

		// Validate sender is a member.
		member, err := d.GetMember(channel, name)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if member == nil {
			fmt.Fprintf(os.Stderr, "%s is not a member of #%s\n", name, channel)
			os.Exit(1)
		}

		if err := d.Send(channel, name, body); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		fmt.Printf("Message sent to #%s\n", channel)
	},
}

func init() {
	sendCmd.Flags().String("channel", "", "Channel name (required)")
	sendCmd.MarkFlagRequired("channel")
	sendCmd.Flags().String("name", "", "Sender instance name (required)")
	sendCmd.MarkFlagRequired("name")
	sendCmd.Flags().String("body", "", "Message body (required)")
	sendCmd.MarkFlagRequired("body")

	rootCmd.AddCommand(sendCmd)
}
