#!/usr/bin/env bash
set -euo pipefail

# Hook: SessionEnd
# Called when a Claude Code session ends.
# Leaves all channels to clean up.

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

# Leave all channels (|| true to ensure exit 0 regardless)
claude-circle leave-all --name "$CLAUDE_CIRCLE_NAME" || true

exit 0
