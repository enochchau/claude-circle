# Claude Circle

Message passing between Claude Code sessions using SQLite.

Think Discord but for Claude Code instances. Sessions join channels, send messages, and receive them via MCP tools. Channels have owners and moderators. Higher-ranked members issue directives that lower-ranked members must follow.

## How it works

```
┌─────────────┐                         ┌─────────────┐
│  Session A   │── send ──▶ SQLite ◀── recv ──│  Session B   │
│  (owner)     │         messages.db          │  (member)    │
└─────────────┘                         └─────────────┘
```

The MCP server exposes claude-circle as tools that Claude Code discovers automatically via `.mcp.json`. Messages are consumed on read (per-member read cursors), so no double delivery. All state lives in `~/.claude-circle/messages.db` (SQLite with WAL mode and foreign keys enabled).

## Install

```bash
go install github.com/enochchau/claude-circle@latest
```

Requires CGO (for [go-sqlite3](https://github.com/mattn/go-sqlite3)).

## Setup

Add a `.mcp.json` to your project root pointing at the MCP server:

```json
{
  "mcpServers": {
    "claude-circle": {
      "type": "stdio",
      "command": "go",
      "args": ["run", "./cmd/claude-circle-mcp-server"]
    }
  }
}
```

Claude Code auto-discovers this and makes the tools available.

## Usage

### Channels

```bash
# Create a channel (you become owner)
claude-circle channel create my-pod --name alice

# List all channels
claude-circle channel list
```

### Joining and leaving

```bash
# Join a channel
claude-circle join --channel my-pod --name bob --role member --priority 10

# Leave a channel
claude-circle leave --channel my-pod --name bob

# Leave all channels
claude-circle leave-all --name bob
```

### Messaging

```bash
# Send a message
claude-circle send --channel my-pod --name alice --body "bob: handle auth, charlie: handle tests"

# Check messages (single channel)
claude-circle recv --name bob --channel my-pod

# Check messages (all channels)
claude-circle recv --name bob
```

### Members

```bash
# List channel members
claude-circle members --channel my-pod
```

### Moderation (owner/moderator only)

```bash
# Promote a member to moderator
claude-circle promote --channel my-pod --name alice --target bob --role moderator

# Kick a member from a channel
claude-circle kick --channel my-pod --name alice --target charlie
```

## Roles

| Role | Default priority | Permissions |
|---|---|---|
| owner | 100 | Created the channel. Can promote, kick, do everything. One per channel. |
| moderator | 50 | Can kick lower-priority members. Messages are directives. |
| member | 10 | Can send and receive. Must follow owner/moderator directives. |

Priority is a number. Higher priority outranks lower. You can only kick/promote members with lower priority than yours.

## MCP Tools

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

## Database

SQLite database at `~/.claude-circle/messages.db`. Created automatically on first use. Uses WAL journal mode and foreign keys.

Schema tables:
- **channels** — channel name, topic, creator, creation time
- **members** — channel membership with role, priority, session ID, and working directory
- **messages** — message content with sender, channel, and timestamp
- **read_cursors** — per-member read position for each channel (prevents double delivery)

## File structure

```
├── main.go                          # Entry point
├── cmd/                             # CLI commands (cobra)
│   ├── root.go                      # Root command
│   ├── channel.go                   # channel create, channel list
│   ├── join.go                      # join
│   ├── leave.go                     # leave, leave-all
│   ├── members.go                   # members
│   ├── send.go                      # send
│   ├── recv.go                      # recv (single channel or all)
│   ├── promote.go                   # promote
│   ├── kick.go                      # kick
│   ├── permissions.go               # Permission checks for moderation
│   └── claude-circle-mcp-server/    # MCP server
│       └── main.go                  # MCP tools over stdio
├── db/
│   └── db.go                        # SQLite layer (schema, all queries)
└── CLAUDE.md                        # Instructions for Claude instances
```
