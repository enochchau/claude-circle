package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/enochchau/claude-circle/db"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// formatChannelMessages formats a map of channel->messages into a markdown string.
func formatChannelMessages(allMsgs map[string][]db.Message) string {
	var sb strings.Builder
	for ch, msgs := range allMsgs {
		fmt.Fprintf(&sb, "## #%s\n", ch)
		for _, m := range msgs {
			fmt.Fprintf(&sb, "**%s**: %s\n", m.FromName, m.Body)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// waitForTmuxReady polls a tmux session's pane output until Claude Code
// appears ready to accept input, or until the timeout is reached.
// It looks for the ">" prompt character that Claude Code displays when idle.
func waitForTmuxReady(session string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	poll := 500 * time.Millisecond

	for time.Now().Before(deadline) {
		out, err := exec.Command("tmux", "capture-pane", "-t", session, "-p").Output()
		if err == nil {
			content := strings.TrimSpace(string(out))
			// Claude Code shows ">" as its input prompt when ready.
			// Check if the last non-empty line ends with or is ">".
			lines := strings.Split(content, "\n")
			for i := len(lines) - 1; i >= 0; i-- {
				line := strings.TrimSpace(lines[i])
				if line == "" {
					continue
				}
				if line == ">" || strings.HasSuffix(line, ">") {
					return nil
				}
				break
			}
		}
		time.Sleep(poll)
	}
	return fmt.Errorf("timeout after %s waiting for claude to be ready in session %q", timeout, session)
}

func main() {
	d, err := db.Open()
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer d.Close()

	s := server.NewMCPServer("claude-circle", "1.0.0")

	s.AddTools(
		spawnWorkerTool(d),
		killWorkerTool(d),
		checkWorkersTool(d),
		sendMessageTool(d),
		recvMessagesTool(d),
		listChannelsTool(d),
		listMembersTool(d),
		cleanupChannelsTool(d),
		cleanupStaleMembersTool(d),
		deleteChannelTool(d),
		nudgeWorkerTool(),
		workerStatusTool(),
	)

	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("serve stdio: %v", err)
	}
}

// ---------------------------------------------------------------------------
// spawn_worker
// ---------------------------------------------------------------------------

func spawnWorkerTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("spawn_worker",
		mcp.WithDescription("Launch a Claude Code worker in a tmux session, join a channel, and start a task"),
		mcp.WithString("channel", mcp.Required(), mcp.Description("Channel name for the worker to join")),
		mcp.WithString("task", mcp.Required(), mcp.Description("Task prompt for the worker")),
		mcp.WithString("worker_name", mcp.Required(), mcp.Description("Name for the worker instance")),
		mcp.WithString("caller_name", mcp.Description("Name of the caller who should own auto-created channels (defaults to worker_name)")),
		mcp.WithString("workdir", mcp.Description("Working directory for the worker (defaults to cwd)")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			channel, err := req.RequireString("channel")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			task, err := req.RequireString("task")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			workerName, err := req.RequireString("worker_name")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			callerName := req.GetString("caller_name", workerName)
			workdir := req.GetString("workdir", "")
			if workdir == "" {
				// Check env vars that may carry the caller's working directory.
				for _, env := range []string{"CLAUDE_WORKING_DIRECTORY", "INIT_CWD"} {
					if v := os.Getenv(env); v != "" {
						workdir = v
						break
					}
				}
			}
			if workdir == "" {
				// Fall back to the MCP server's own CWD — typically the project root
				// since Claude Code launches the server from the project directory.
				if cwd, err := os.Getwd(); err == nil {
					workdir = cwd
				}
			}
			if workdir == "" {
				return mcp.NewToolResultError("workdir parameter is required: unable to determine caller's working directory from environment"), nil
			}

			// Ensure channel exists — attempt create and ignore "already exists" to
			// avoid TOCTOU race between GetChannel and CreateChannel.
			if err := d.CreateChannel(channel, callerName); err != nil {
				// Check if channel already exists (not a real error).
				ch, getErr := d.GetChannel(channel)
				if getErr != nil || ch == nil {
					return mcp.NewToolResultError(fmt.Sprintf("create channel: %v", err)), nil
				}
				// Channel already existed, that's fine.
			}

			// Auto-join the caller to the channel if they're not already a member.
			member, err := d.GetMember(channel, callerName)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("check caller membership: %v", err)), nil
			}
			if member == nil {
				if err := d.AddMember(channel, callerName, "", "owner", db.PriorityOwner, workdir, ""); err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("auto-join caller: %v", err)), nil
				}
			}

			// Build the claude prompt that joins the channel and starts work.
			prompt := fmt.Sprintf(
				`You are %s. Join claude-circle channel %q then do this task: %s

On startup run:
claude-circle join --channel %s --name %s --task %q
Check your peers with: claude-circle members --channel %s
Then begin work. Send progress updates via:
claude-circle send --channel %s --name %s --body "your update"`,
				workerName, channel, task,
				channel, workerName, task,
				channel,
				channel, workerName,
			)

			sessionName := fmt.Sprintf("cc-%s", workerName)

			// Launch claude interactively in tmux.
			cmd := exec.Command("tmux", "new-session", "-d", "-s", sessionName, "-c", workdir,
				"claude",
			)
			if out, err := cmd.CombinedOutput(); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("tmux: %v\n%s", err, string(out))), nil
			}

			// Poll tmux pane until Claude Code is ready for input.
			if err := waitForTmuxReady(sessionName, 30*time.Second); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("waiting for claude to start: %v", err)), nil
			}

			// Send the initial prompt via tmux send-keys.
			sendCmd := exec.Command("tmux", "send-keys", "-t", sessionName, prompt, "Enter")
			if out, err := sendCmd.CombinedOutput(); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("tmux send-keys: %v\n%s", err, string(out))), nil
			}

			return mcp.NewToolResultText(fmt.Sprintf(
				"Worker %q spawned in tmux session %q on channel %q\nworkdir: %s",
				workerName, sessionName, channel, workdir,
			)), nil
		},
	}
}

// ---------------------------------------------------------------------------
// kill_worker
// ---------------------------------------------------------------------------

func killWorkerTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("kill_worker",
		mcp.WithDescription("Kill a worker's tmux session and remove it from all channels"),
		mcp.WithString("worker_name", mcp.Required(), mcp.Description("Name of the worker to kill (tmux session cc-<worker_name>)")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			workerName, err := req.RequireString("worker_name")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}

			sessionName := fmt.Sprintf("cc-%s", workerName)

			// Kill the tmux session.
			killCmd := exec.Command("tmux", "kill-session", "-t", sessionName)
			killOut, killErr := killCmd.CombinedOutput()

			// Leave all channels regardless of whether tmux kill succeeded
			// (session may already be dead).
			if err := d.LeaveAll(workerName); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("leave all channels: %v", err)), nil
			}

			if killErr != nil {
				return mcp.NewToolResultText(fmt.Sprintf(
					"Worker %q removed from all channels. tmux session %q was not running: %s",
					workerName, sessionName, strings.TrimSpace(string(killOut)),
				)), nil
			}

			return mcp.NewToolResultText(fmt.Sprintf(
				"Worker %q killed (tmux session %q terminated) and removed from all channels.",
				workerName, sessionName,
			)), nil
		},
	}
}

// ---------------------------------------------------------------------------
// cleanup_stale_members
// ---------------------------------------------------------------------------

// tmuxSessionExists checks whether a tmux session with the given name exists.
func tmuxSessionExists(session string) bool {
	err := exec.Command("tmux", "has-session", "-t", session).Run()
	return err == nil
}

func cleanupStaleMembersTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("cleanup_stale_members",
		mcp.WithDescription("Detect dead tmux sessions (cc-*) and remove their stale member records from all channels"),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			allMembers, err := d.GetAllMembers()
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("get all members: %v", err)), nil
			}

			// Collect unique instance names that look like spawned workers
			// (they have cc-<name> tmux sessions).
			seen := make(map[string]bool)
			var stale []string
			for _, m := range allMembers {
				if seen[m.InstanceName] {
					continue
				}
				seen[m.InstanceName] = true

				sessionName := fmt.Sprintf("cc-%s", m.InstanceName)
				if !tmuxSessionExists(sessionName) {
					stale = append(stale, m.InstanceName)
				}
			}

			if len(stale) == 0 {
				return mcp.NewToolResultText("No stale members found."), nil
			}

			for _, name := range stale {
				if err := d.LeaveAll(name); err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("remove stale member %q: %v", name, err)), nil
				}
			}

			return mcp.NewToolResultText(fmt.Sprintf(
				"Removed %d stale member(s): %s",
				len(stale), strings.Join(stale, ", "),
			)), nil
		},
	}
}

// ---------------------------------------------------------------------------
// check_workers
// ---------------------------------------------------------------------------

func checkWorkersTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("check_workers",
		mcp.WithDescription("Receive all unread messages for a caller across all channels"),
		mcp.WithString("name", mcp.Required(), mcp.Description("Caller's instance name")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name, err := req.RequireString("name")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}

			allMsgs, err := d.RecvAll(name)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("recv all: %v", err)), nil
			}

			if len(allMsgs) == 0 {
				return mcp.NewToolResultText("No new messages."), nil
			}

			return mcp.NewToolResultText(formatChannelMessages(allMsgs)), nil
		},
	}
}

// ---------------------------------------------------------------------------
// send_message
// ---------------------------------------------------------------------------

func sendMessageTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("send_message",
		mcp.WithDescription("Send a message to a channel"),
		mcp.WithString("channel", mcp.Required(), mcp.Description("Channel name")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Sender's instance name")),
		mcp.WithString("body", mcp.Required(), mcp.Description("Message body")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			channel, err := req.RequireString("channel")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			name, err := req.RequireString("name")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			body, err := req.RequireString("body")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}

			if err := d.Send(channel, name, body); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("send: %v", err)), nil
			}
			return mcp.NewToolResultText("Message sent."), nil
		},
	}
}

// ---------------------------------------------------------------------------
// recv_messages
// ---------------------------------------------------------------------------

func recvMessagesTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("recv_messages",
		mcp.WithDescription("Receive unread messages from one or all channels"),
		mcp.WithString("name", mcp.Required(), mcp.Description("Receiver's instance name")),
		mcp.WithString("channel", mcp.Description("Specific channel (omit for all channels)")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name, err := req.RequireString("name")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			channel := req.GetString("channel", "")

			if channel != "" {
				msgs, err := d.Recv(channel, name)
				if err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("recv: %v", err)), nil
				}
				if len(msgs) == 0 {
					return mcp.NewToolResultText("No new messages."), nil
				}
				var sb strings.Builder
				for _, m := range msgs {
					fmt.Fprintf(&sb, "**%s**: %s\n", m.FromName, m.Body)
				}
				return mcp.NewToolResultText(sb.String()), nil
			}

			allMsgs, err := d.RecvAll(name)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("recv all: %v", err)), nil
			}
			if len(allMsgs) == 0 {
				return mcp.NewToolResultText("No new messages."), nil
			}

			return mcp.NewToolResultText(formatChannelMessages(allMsgs)), nil
		},
	}
}

// ---------------------------------------------------------------------------
// list_channels
// ---------------------------------------------------------------------------

func listChannelsTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("list_channels",
		mcp.WithDescription("List all channels with member counts"),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			channels, err := d.ListChannels()
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("list channels: %v", err)), nil
			}

			if len(channels) == 0 {
				return mcp.NewToolResultText("No channels."), nil
			}

			var sb strings.Builder
			for _, ch := range channels {
				members, err := d.GetMembers(ch.Name)
				if err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("get members of %q: %v", ch.Name, err)), nil
				}
				fmt.Fprintf(&sb, "- **%s** (owner: %s, members: %d)\n", ch.Name, ch.CreatedBy, len(members))
			}
			return mcp.NewToolResultText(sb.String()), nil
		},
	}
}

// ---------------------------------------------------------------------------
// list_members
// ---------------------------------------------------------------------------

func listMembersTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("list_members",
		mcp.WithDescription("List members of a channel"),
		mcp.WithString("channel", mcp.Required(), mcp.Description("Channel name")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			channel, err := req.RequireString("channel")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}

			members, err := d.GetMembers(channel)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("get members: %v", err)), nil
			}

			if len(members) == 0 {
				return mcp.NewToolResultText("No members."), nil
			}

			var sb strings.Builder
			for _, m := range members {
				task := m.Task
				if task == "" {
					task = "no task"
				}
				fmt.Fprintf(&sb, "- **%s** (role: %s, priority: %d) — %s\n", m.InstanceName, m.Role, m.Priority, task)
			}
			return mcp.NewToolResultText(sb.String()), nil
		},
	}
}

// ---------------------------------------------------------------------------
// cleanup_channels
// ---------------------------------------------------------------------------

func cleanupChannelsTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("cleanup_channels",
		mcp.WithDescription("Delete all channels with 0 members"),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			channels, err := d.ListChannels()
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("list channels: %v", err)), nil
			}

			var deleted []string
			for _, ch := range channels {
				members, err := d.GetMembers(ch.Name)
				if err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("get members of %q: %v", ch.Name, err)), nil
				}
				if len(members) == 0 {
					if err := d.DeleteChannel(ch.Name); err != nil {
						return mcp.NewToolResultError(fmt.Sprintf("delete %q: %v", ch.Name, err)), nil
					}
					deleted = append(deleted, ch.Name)
				}
			}

			if len(deleted) == 0 {
				return mcp.NewToolResultText("No empty channels to clean up."), nil
			}
			return mcp.NewToolResultText(fmt.Sprintf("Deleted %d channel(s): %s", len(deleted), strings.Join(deleted, ", "))), nil
		},
	}
}

// ---------------------------------------------------------------------------
// delete_channel
// ---------------------------------------------------------------------------

func deleteChannelTool(d *db.DB) server.ServerTool {
	tool := mcp.NewTool("delete_channel",
		mcp.WithDescription("Delete a specific empty channel"),
		mcp.WithString("channel", mcp.Required(), mcp.Description("Channel name to delete")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			channel, err := req.RequireString("channel")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}

			// Use DeleteChannelIfEmpty for atomic check+delete (no TOCTOU race).
			if err := d.DeleteChannelIfEmpty(channel); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("delete channel: %v", err)), nil
			}
			return mcp.NewToolResultText(fmt.Sprintf("Channel %q deleted.", channel)), nil
		},
	}
}

// ---------------------------------------------------------------------------
// nudge_worker
// ---------------------------------------------------------------------------

func nudgeWorkerTool() server.ServerTool {
	tool := mcp.NewTool("nudge_worker",
		mcp.WithDescription("Send a message to a worker's tmux session via send-keys"),
		mcp.WithString("worker_name", mcp.Required(), mcp.Description("Name of the worker (session will be cc-<worker_name>)")),
		mcp.WithString("message", mcp.Required(), mcp.Description("Message to send to the worker's tmux session")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			workerName, err := req.RequireString("worker_name")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			message, err := req.RequireString("message")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}

			sessionName := fmt.Sprintf("cc-%s", workerName)

			// Verify the tmux session exists.
			if err := exec.Command("tmux", "has-session", "-t", sessionName).Run(); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("tmux session %q does not exist", sessionName)), nil
			}

			// Send the message followed by Enter.
			sendCmd := exec.Command("tmux", "send-keys", "-t", sessionName, message, "Enter")
			if out, err := sendCmd.CombinedOutput(); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("tmux send-keys: %v\n%s", err, string(out))), nil
			}

			return mcp.NewToolResultText(fmt.Sprintf("Nudged worker %q in session %q.", workerName, sessionName)), nil
		},
	}
}

// ---------------------------------------------------------------------------
// worker_status
// ---------------------------------------------------------------------------

func workerStatusTool() server.ServerTool {
	tool := mcp.NewTool("worker_status",
		mcp.WithDescription("Get the tmux pane output of claude-circle workers. Shows last 30 lines for a specific worker, or lists all cc-* sessions with a preview."),
		mcp.WithString("worker_name", mcp.Description("Worker name (without cc- prefix). If omitted, lists all cc-* sessions.")),
	)

	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			workerName := req.GetString("worker_name", "")

			if workerName != "" {
				session := fmt.Sprintf("cc-%s", workerName)
				out, err := exec.Command("tmux", "capture-pane", "-t", session, "-p", "-S", "-30").Output()
				if err != nil {
					return mcp.NewToolResultError(fmt.Sprintf("failed to capture pane for session %q: %v", session, err)), nil
				}
				return mcp.NewToolResultText(fmt.Sprintf("## %s (last 30 lines)\n```\n%s```\n", session, string(out))), nil
			}

			// List all cc-* tmux sessions.
			out, err := exec.Command("tmux", "list-sessions", "-F", "#{session_name}").Output()
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("failed to list tmux sessions: %v (is tmux running?)", err)), nil
			}

			var sb strings.Builder
			sessions := strings.Split(strings.TrimSpace(string(out)), "\n")
			found := false
			for _, s := range sessions {
				s = strings.TrimSpace(s)
				if !strings.HasPrefix(s, "cc-") {
					continue
				}
				found = true
				preview, err := exec.Command("tmux", "capture-pane", "-t", s, "-p", "-S", "-5").Output()
				if err != nil {
					fmt.Fprintf(&sb, "## %s\n_failed to capture pane: %v_\n\n", s, err)
					continue
				}
				// Trim trailing blank lines from preview.
				lines := strings.TrimRight(string(preview), "\n\t ")
				fmt.Fprintf(&sb, "## %s\n```\n%s\n```\n\n", s, lines)
			}

			if !found {
				return mcp.NewToolResultText("No cc-* tmux sessions found."), nil
			}

			return mcp.NewToolResultText(sb.String()), nil
		},
	}
}
