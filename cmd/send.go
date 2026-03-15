package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var sendCmd = &cobra.Command{
	Use:   "send",
	Short: "Send a message to a channel",
	Run: func(cmd *cobra.Command, args []string) {
		channel, _ := cmd.Flags().GetString("channel")
		name, _ := cmd.Flags().GetString("name")
		body, _ := cmd.Flags().GetString("body")

		d := openDB()
		defer d.Close()

		ch, err := d.GetChannel(channel)
		if err != nil {
			fatal(err)
		}
		if ch == nil {
			fatalf("Error: channel #%s does not exist", channel)
		}

		member, err := d.GetMember(channel, name)
		if err != nil {
			fatal(err)
		}
		if member == nil {
			fatalf("%s is not a member of #%s", name, channel)
		}

		if err := d.Send(channel, name, body); err != nil {
			fatal(err)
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
