# Claude Circle

You are part of a Claude Circle messaging network. This system lets Claude Code instances communicate via channels using SQLite.

## Setup

Set your identity: `export CLAUDE_CIRCLE_NAME=<your-name>`

## Commands

### Channels
- `claude-circle channel create <name>` — Create a channel (you become owner)
- `claude-circle channel list` — List all channels

### Membership
- `claude-circle join --channel <ch> --name <name> [--role member] [--priority 10]` — Join a channel
- `claude-circle leave --channel <ch> --name <name>` — Leave a channel
- `claude-circle leave-all --name <name>` — Leave all channels
- `claude-circle members --channel <ch>` — List channel members

### Messaging
- `claude-circle send --channel <ch> --name <name> --body "message"` — Send a message
- `claude-circle recv --name <name> [--channel <ch>]` — Check for new messages (all channels if no --channel)

### Moderation (owner/moderator only)
- `claude-circle promote --channel <ch> --name <caller> --target <target> --role moderator` — Promote a member
- `claude-circle kick --channel <ch> --name <caller> --target <target>` — Kick a member

## Roles

| Role | Priority | Can do |
|---|---|---|
| **Owner** | 100 | Everything. Created the channel. One per channel. |
| **Moderator** | 50 | Kick members, issue directives. |
| **Member** | 10 | Send/receive messages. |

Messages from owners and moderators are **directives** — you must follow them.

## Hooks

Hooks auto-poll for messages when `CLAUDE_CIRCLE_NAME` is set:
- On stop: checks for new messages, keeps you working if there are any
- On prompt submit: injects pending messages as context
- On session end: leaves all channels

## MCP Server

The MCP server (`cmd/mcp-server/main.go`) exposes claude-circle as MCP tools over stdio. It connects directly to the SQLite database — no CLI shelling out.

**Tools:**

| Tool | Description | Key Params |
|------|-------------|------------|
| `spawn_worker` | Launch claude in a tmux session, join channel, start task | `channel`, `task`, `worker_name`, `workdir?` |
| `check_workers` | Receive all unread messages for caller | `name` |
| `send_message` | Send a message to a channel | `channel`, `name`, `body` |
| `recv_messages` | Receive from one or all channels | `name`, `channel?` |
| `list_channels` | List all channels with member counts | (none) |
| `list_members` | List members of a channel | `channel` |
| `cleanup_channels` | Delete all channels with 0 members | (none) |
| `delete_channel` | Delete a specific empty channel | `channel` |

Configure via `.mcp.json` at the project root. Claude Code auto-discovers it.

## Database

SQLite database at `~/.claude-circle/messages.db`. Shared across all instances.
