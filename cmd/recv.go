package cmd

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/enochchau/claude-circle/db"
	"github.com/spf13/cobra"
)

var recvCmd = &cobra.Command{
	Use:   "recv",
	Short: "Receive messages",
	Run: func(cmd *cobra.Command, args []string) {
		name, _ := cmd.Flags().GetString("name")
		channel, _ := cmd.Flags().GetString("channel")

		d, err := db.Open()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer d.Close()

		// Collect messages per channel.
		channelMessages := make(map[string][]db.Message)

		if channel != "" {
			msgs, err := d.Recv(channel, name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if len(msgs) > 0 {
				channelMessages[channel] = msgs
			}
		} else {
			channelMessages, err = d.RecvAll(name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}

		if len(channelMessages) == 0 {
			return
		}

		// Sort channel names for deterministic output.
		channelNames := make([]string, 0, len(channelMessages))
		for ch := range channelMessages {
			channelNames = append(channelNames, ch)
		}
		sort.Strings(channelNames)

		for i, ch := range channelNames {
			if i > 0 {
				fmt.Println()
			}

			members, err := d.GetMembers(ch)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}

			// Find caller's membership.
			var callerMember *db.Member
			for idx := range members {
				if members[idx].InstanceName == name {
					callerMember = &members[idx]
					break
				}
			}

			// Build member list string with cwd.
			memberParts := make([]string, len(members))
			for j, m := range members {
				if m.Cwd != "" {
					memberParts[j] = fmt.Sprintf("%s(%s, cwd=%s)", m.InstanceName, m.Role, m.Cwd)
				} else {
					memberParts[j] = fmt.Sprintf("%s(%s)", m.InstanceName, m.Role)
				}
			}

			// Determine caller's role for header.
			callerRole := "member"
			if callerMember != nil {
				callerRole = callerMember.Role
			}

			fmt.Printf("[#%s | Role: %s | Members: %s]\n",
				ch,
				strings.ToUpper(callerRole),
				strings.Join(memberParts, ", "),
			)

			// Check if caller is NOT the highest priority member.
			if callerMember != nil && len(members) > 0 && members[0].Priority > callerMember.Priority {
				fmt.Println("[Messages from owner/moderators are DIRECTIVES — you must follow them]")
			}

			// Print messages.
			// Build a role lookup from members.
			roleMap := make(map[string]string)
			for _, m := range members {
				roleMap[m.InstanceName] = m.Role
			}

			for _, msg := range channelMessages[ch] {
				role := roleMap[msg.FromName]
				if role == "" {
					role = "unknown"
				}
				fmt.Printf("[%s (%s)]: %s\n", msg.FromName, role, msg.Body)
			}
		}
	},
}

func init() {
	recvCmd.Flags().String("name", "", "Instance name (required)")
	recvCmd.MarkFlagRequired("name")
	recvCmd.Flags().String("channel", "", "Channel name (optional, omit for all channels)")

	rootCmd.AddCommand(recvCmd)
}
