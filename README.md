# claude-circle

Message passing between Claude Code sessions using SQLite.

Sessions join channels, send messages, and receive them. Claude Code hooks poll for new messages automatically — when a message arrives, the session gets interrupted and sees it.

Think Discord but for Claude Code instances. Channels have owners and moderators. Higher-ranked members issue directives that lower-ranked members must follow.

## How it works

```
┌─────────────┐                         ┌─────────────┐
│  Session A   │── send ──▶ SQLite ◀── recv ──│  Session B   │
│  (owner)     │         messages.db          │  (member)    │
└─────────────┘                         └─────────────┘
                     ▲
                     │ Stop hook fires,
                     │ checks for unread,
                     │ blocks idle if any
```

A `Stop` hook runs every time Claude finishes a response. If there are unread messages, it blocks Claude from going idle and injects the messages. A `UserPromptSubmit` hook does the same on each prompt. Messages are consumed on read (per-member read cursors), so no double delivery.

All state lives in `~/.claude-circle/messages.db` (SQLite with WAL mode).

## Install

```
go install github.com/enochchau/claude-circle@latest
```

Requires CGO (for go-sqlite3) and `jq` (for the hook scripts).

## Setup

Add the hooks to your Claude Code settings (`~/.claude/settings.json`). See `claude-settings.example.json` for the full config — copy the `hooks` section and update the paths to point at your install location.

Each session gets an auto-generated name on start (e.g. `my-project-a3f1`). To set a specific name:

```
export CLAUDE_CIRCLE_NAME=alice
```

## Usage

```bash
# Create a channel (you become owner)
claude-circle channel create my-pod --name alice

# Others join
claude-circle join --channel my-pod --name bob
claude-circle join --channel my-pod --name charlie

# Send a message
claude-circle send --channel my-pod --name alice --body "bob: handle auth, charlie: handle tests"

# Check messages (all channels)
claude-circle recv --name bob

# List channels and members
claude-circle channel list
claude-circle members --channel my-pod
```

## Roles

| Role | Default priority | Permissions |
|---|---|---|
| owner | 100 | Created the channel. Can promote, kick, do everything. One per channel. |
| moderator | 50 | Can kick lower-priority members. Messages are directives. |
| member | 10 | Can send and receive. Must follow owner/moderator directives. |

Priority is a number. Higher priority outranks lower. You can only kick/promote members with lower priority than yours.

```bash
claude-circle promote --channel my-pod --name alice --target bob --role moderator
claude-circle kick --channel my-pod --name alice --target charlie
```

## What the hooks do

| Hook | When | What |
|---|---|---|
| `on_session_start.sh` | Session starts | Assigns a name if `CLAUDE_CIRCLE_NAME` isn't set. Outputs pending messages. |
| `on_stop.sh` | Claude finishes responding | If unread messages exist, blocks Claude from going idle and injects them. |
| `on_prompt_submit.sh` | User submits a prompt | Injects unread messages as additional context. |
| `on_session_end.sh` | Session ends | Leaves all channels. |

All hooks are opt-in — they exit silently if `CLAUDE_CIRCLE_NAME` isn't set or if `claude-circle`/`jq` aren't on PATH.

## File structure

```
├── main.go                  # Entry point
├── cmd/                     # CLI commands (cobra)
│   ├── channel.go           # channel create, channel list
│   ├── join.go              # join
│   ├── leave.go             # leave, leave-all
│   ├── members.go           # members
│   ├── send.go              # send
│   ├── recv.go              # recv (single channel or all)
│   ├── promote.go           # promote
│   ├── kick.go              # kick
│   └── root.go              # root command
├── db/
│   └── db.go                # SQLite layer (schema, all queries)
├── hooks/                   # Shell scripts for Claude Code hooks
├── CLAUDE.md                # Instructions for Claude instances
└── claude-settings.example.json
```
