#!/usr/bin/env bash
set -euo pipefail

# Hook: SessionStart
# Called when a new Claude Code session begins.
# Outputs any pending messages as plain text for context injection.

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

# Output any pending messages as plain text (|| true to handle non-zero exit on no messages)
claude-circle recv --name "$CLAUDE_CIRCLE_NAME" || true

exit 0
