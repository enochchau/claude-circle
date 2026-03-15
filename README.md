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
go install github.com/enochchau/claude-circle/cmd/claude-circle-mcp-server@latest
```

Requires CGO (for [go-sqlite3](https://github.com/mattn/go-sqlite3)).

## Setup

Add a `.mcp.json` to your project root pointing at the MCP server:

```json
{
  "mcpServers": {
    "claude-circle": {
      "command": "claude-circle-mcp-server"
    }
  }
}
```

Or run from source:

```json
{
  "mcpServers": {
    "claude-circle": {
      "command": "go",
      "args": ["run", "./cmd/claude-circle-mcp-server"]
    }
  }
}
```

Claude Code auto-discovers this and makes the tools available.

## Usage

All interaction happens through MCP tools. Ask Claude Code to spawn workers, send messages, or check on progress — it will call the appropriate tools.

### Spawning workers

Tell Claude Code to spawn workers with tasks:

> "Spawn 3 workers to refactor the auth, api, and db packages"

Claude Code calls `spawn_worker` for each, which:
1. Creates a channel (if needed) and joins as owner
2. Adds the worker as a channel member
3. Launches a Claude Code instance in a tmux session
4. Sends the task prompt to the worker

### Monitoring

- Ask Claude Code to check on workers — it calls `check_workers` or `worker_status`
- Attach to a worker's tmux session directly: `tmux attach -t cc-<worker_name>`
- List all worker sessions: `tmux ls | grep cc-`

### Messaging

Workers communicate through channels via `send_message` and `recv_messages`. Messages from owners and moderators are **directives** that workers must follow.

## Roles

| Role | Default priority | Permissions |
|---|---|---|
| owner | 100 | Created the channel. Can do everything. One per channel. |
| moderator | 50 | Can kick lower-priority members. Messages are directives. |
| member | 10 | Can send and receive. Must follow owner/moderator directives. |

## MCP Tools

| Tool | Description | Key Params |
|------|-------------|------------|
| `spawn_worker` | Launch Claude Code in a tmux session, join channel, start task | `channel`, `task`, `worker_name`, `workdir?` |
| `kill_worker` | Kill a worker's tmux session and remove from all channels | `worker_name` |
| `check_workers` | Receive all unread messages for caller | `name` |
| `worker_status` | Get tmux pane output of workers | `worker_name?` |
| `nudge_worker` | Send a message to a worker's tmux session | `worker_name`, `message` |
| `send_message` | Send a message to a channel | `channel`, `name`, `body` |
| `recv_messages` | Receive from one or all channels | `name`, `channel?` |
| `list_channels` | List all channels with member counts | (none) |
| `list_members` | List members of a channel | `channel` |
| `cleanup_channels` | Delete all channels with 0 members | (none) |
| `cleanup_stale_members` | Detect dead tmux sessions and remove stale members | (none) |
| `delete_channel` | Delete a specific empty channel | `channel` |

## Database

SQLite database at `~/.claude-circle/messages.db`. Created automatically on first use. Uses WAL journal mode and foreign keys.

Schema tables:
- **channels** — channel name, topic, creator, creation time
- **members** — channel membership with role, priority, session ID, and working directory
- **messages** — message content with sender, channel, and timestamp
- **read_cursors** — per-member read position for each channel (prevents double delivery)

## Building

```bash
make build    # build to bin/
make install  # go install
make test     # run tests
make fmt      # go fmt
make vet      # go vet
make lint     # golangci-lint (if installed)
make clean    # remove bin/
```

## File structure

```
├── cmd/
│   └── claude-circle-mcp-server/
│       └── main.go              # MCP server (all tools over stdio)
├── db/
│   ├── db.go                    # SQLite layer (schema, all queries)
│   └── db_test.go               # Database tests
├── Makefile                     # Build targets
├── CLAUDE.md                    # Instructions for Claude instances
└── .mcp.json                   # MCP server config
```
