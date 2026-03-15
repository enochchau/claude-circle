#!/usr/bin/env bash
# Stop hook: check for unread claude-circle messages after each response.
# If messages exist, exits 2 with formatted messages on stderr — this blocks
# Claude and feeds the messages back as context, creating a natural
# message-processing loop without explicit polling.

set -euo pipefail

# Only run if this instance has a claude-circle identity.
[ -z "${CLAUDE_CIRCLE_NAME:-}" ] && exit 0

DB="$HOME/.claude-circle/messages.db"
[ ! -f "$DB" ] && exit 0

NAME="$CLAUDE_CIRCLE_NAME"

# Sanitize NAME: only allow alphanumeric, hyphens, underscores.
if [[ ! "$NAME" =~ ^[a-zA-Z0-9_-]+$ ]]; then
  exit 0
fi

# Atomically fetch unread messages and advance read cursors in one transaction.
MESSAGES=$(sqlite3 "$DB" <<SQL
BEGIN;

SELECT m.channel_name || '	' || m.from_name || '	' || m.body
FROM messages m
JOIN members mb ON mb.channel_name = m.channel_name AND mb.instance_name = '$NAME'
LEFT JOIN read_cursors rc ON rc.channel_name = m.channel_name AND rc.instance_name = '$NAME'
WHERE m.id > COALESCE(rc.last_read_id, 0)
ORDER BY m.channel_name, m.id;

INSERT OR REPLACE INTO read_cursors (channel_name, instance_name, last_read_id)
SELECT m.channel_name, '$NAME', MAX(m.id)
FROM messages m
JOIN members mb ON mb.channel_name = m.channel_name AND mb.instance_name = '$NAME'
LEFT JOIN read_cursors rc ON rc.channel_name = m.channel_name AND rc.instance_name = '$NAME'
WHERE m.id > COALESCE(rc.last_read_id, 0)
GROUP BY m.channel_name;

COMMIT;
SQL
)

[ -z "$MESSAGES" ] && exit 0

# Format and output to stderr (exit 2 = block with feedback to Claude).
{
  echo "New claude-circle messages for $NAME:"
  echo ""
  CURRENT_CHANNEL=""
  while IFS=$'\t' read -r channel from body; do
    if [ "$channel" != "$CURRENT_CHANNEL" ]; then
      [ -n "$CURRENT_CHANNEL" ] && echo ""
      echo "## #$channel"
      CURRENT_CHANNEL="$channel"
    fi
    echo "**$from**: $body"
  done <<< "$MESSAGES"
  echo ""
  echo "Process these messages and respond via send_message MCP tool (channel, name: $NAME)."
} >&2

exit 2
