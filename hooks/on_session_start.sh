#!/usr/bin/env bash
set -euo pipefail

# Hook: SessionStart
# Called when a new Claude Code session begins.
# Assigns a random name if CLAUDE_CIRCLE_NAME is not set.
# Outputs any pending messages as plain text for context injection.

# Consume stdin to avoid broken pipe
cat > /dev/null

# Graceful degradation: exit if claude-circle is not on PATH
if ! command -v claude-circle &> /dev/null; then
  exit 0
fi

# Generate a name from the working directory if not set
if [[ -z "${CLAUDE_CIRCLE_NAME:-}" ]]; then
  dir_name="$(basename "$PWD")"
  random_suffix="$(head -c 2 /dev/urandom | xxd -p)"
  CLAUDE_CIRCLE_NAME="${dir_name}-${random_suffix}"
  if [[ -n "${CLAUDE_ENV_FILE:-}" ]]; then
    echo "export CLAUDE_CIRCLE_NAME=${CLAUDE_CIRCLE_NAME}" >> "$CLAUDE_ENV_FILE"
  fi
fi

echo "Claude Circle identity: ${CLAUDE_CIRCLE_NAME}"

# Output any pending messages as plain text (|| true to handle non-zero exit on no messages)
claude-circle recv --name "$CLAUDE_CIRCLE_NAME" || true

exit 0
