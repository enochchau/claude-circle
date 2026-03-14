#!/usr/bin/env bash
set -euo pipefail

# Hook: Stop
# Called when Claude Code is about to stop.
# If there are unread messages, blocks the stop and injects them.
# Requires: jq (for safe JSON construction)

# Consume stdin to avoid broken pipe
cat > /dev/null

# Opt-in: exit silently if CLAUDE_CIRCLE_NAME is not set
if [[ -z "${CLAUDE_CIRCLE_NAME:-}" ]]; then
  exit 0
fi

# Graceful degradation: exit if claude-circle is not on PATH
if ! command -v claude-circle &> /dev/null; then
  exit 0
fi

# Graceful degradation: exit if jq is not on PATH
if ! command -v jq &> /dev/null; then
  exit 0
fi

# Check for unread messages (|| true to handle non-zero exit on no messages)
messages="$(claude-circle recv --name "$CLAUDE_CIRCLE_NAME" || true)"

if [[ -n "$messages" ]]; then
  # Block the stop and inject messages as the reason
  jq -n --arg reason "$messages" '{"decision": "block", "reason": $reason}'
fi

# No messages: exit 0 with no output (Claude stops normally)
exit 0
