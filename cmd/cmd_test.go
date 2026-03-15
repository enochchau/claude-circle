package cmd_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildBinary compiles the CLI binary into a temp directory and returns its path.
func buildBinary(t *testing.T) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "claude-circle")
	cmd := exec.Command("go", "build", "-o", binPath, "github.com/enochchau/claude-circle")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build binary: %v\n%s", err, out)
	}
	return binPath
}

// runCLI executes the CLI binary with HOME overridden so we use an isolated DB.
// Returns stdout, stderr, and exit code.
func runCLI(t *testing.T, bin, home string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "HOME="+home)

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		exitCode = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run CLI: %v", err)
	}
	return stdout.String(), stderr.String(), exitCode
}

func TestChannelCreateAndList(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	// Create a channel.
	stdout, _, code := runCLI(t, bin, home, "channel", "create", "test-ch", "--name", "alice")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "Channel #test-ch created") {
		t.Fatalf("unexpected output: %q", stdout)
	}

	// List channels.
	stdout, _, code = runCLI(t, bin, home, "channel", "list")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "#test-ch") {
		t.Fatalf("channel not listed: %q", stdout)
	}
	if !strings.Contains(stdout, "creator=alice") {
		t.Fatalf("creator not shown: %q", stdout)
	}
	if !strings.Contains(stdout, "members=1") {
		t.Fatalf("member count wrong: %q", stdout)
	}
}

func TestChannelListEmpty(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	stdout, _, code := runCLI(t, bin, home, "channel", "list")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "No channels") {
		t.Fatalf("expected 'No channels', got %q", stdout)
	}
}

func TestJoinAndMembers(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	// Create channel + join as owner.
	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")

	// Join as member (no --role flag needed, always joins as member).
	stdout, _, code := runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "bob joined #dev as member") {
		t.Fatalf("unexpected output: %q", stdout)
	}

	// List members.
	stdout, _, code = runCLI(t, bin, home, "members", "--channel", "dev")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "alice") || !strings.Contains(stdout, "bob") {
		t.Fatalf("members not listed: %q", stdout)
	}
	// alice (owner, priority 100) should appear before bob (member, priority 10).
	aliceIdx := strings.Index(stdout, "alice")
	bobIdx := strings.Index(stdout, "bob")
	if aliceIdx > bobIdx {
		t.Fatalf("expected alice before bob in members list: %q", stdout)
	}
}

func TestMembersEmpty(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	// GetMembers on a non-existent channel returns empty list, not error.
	stdout, _, code := runCLI(t, bin, home, "members", "--channel", "nonexistent")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "No members") {
		t.Fatalf("expected 'No members', got %q", stdout)
	}
}

func TestLeaveAndLeaveAll(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "ch1", "--name", "alice")
	runCLI(t, bin, home, "channel", "create", "ch2", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "ch1", "--name", "bob")
	runCLI(t, bin, home, "join", "--channel", "ch2", "--name", "bob")

	// Leave one channel.
	stdout, _, code := runCLI(t, bin, home, "leave", "--channel", "ch1", "--name", "bob")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "bob left #ch1") {
		t.Fatalf("unexpected output: %q", stdout)
	}

	// Verify bob is still in ch2.
	stdout, _, _ = runCLI(t, bin, home, "members", "--channel", "ch2")
	if !strings.Contains(stdout, "bob") {
		t.Fatalf("bob should still be in ch2: %q", stdout)
	}

	// Leave all.
	runCLI(t, bin, home, "join", "--channel", "ch1", "--name", "bob")
	stdout, _, code = runCLI(t, bin, home, "leave-all", "--name", "bob")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "bob left all channels") {
		t.Fatalf("unexpected output: %q", stdout)
	}
}

func TestSendAndRecv(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")

	// Send a message.
	stdout, _, code := runCLI(t, bin, home, "send", "--channel", "dev", "--name", "alice", "--body", "hello world")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "Message sent to #dev") {
		t.Fatalf("unexpected output: %q", stdout)
	}

	// Recv as bob.
	stdout, _, code = runCLI(t, bin, home, "recv", "--name", "bob", "--channel", "dev")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "hello world") {
		t.Fatalf("message not received: %q", stdout)
	}
	if !strings.Contains(stdout, "alice (owner)") {
		t.Fatalf("sender role not shown: %q", stdout)
	}

	// Second recv should return nothing (cursor advanced).
	stdout, _, code = runCLI(t, bin, home, "recv", "--name", "bob", "--channel", "dev")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if strings.Contains(stdout, "hello world") {
		t.Fatalf("message should not repeat: %q", stdout)
	}
}

func TestSendNonMember(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")

	// Try to send as non-member.
	_, stderr, code := runCLI(t, bin, home, "send", "--channel", "dev", "--name", "stranger", "--body", "hi")
	if code == 0 {
		t.Fatal("expected non-zero exit code for non-member send")
	}
	if !strings.Contains(stderr, "not a member") {
		t.Fatalf("expected 'not a member' error, got %q", stderr)
	}
}

func TestRecvAllChannels(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "ch1", "--name", "alice")
	runCLI(t, bin, home, "channel", "create", "ch2", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "ch1", "--name", "bob")
	runCLI(t, bin, home, "join", "--channel", "ch2", "--name", "bob")

	runCLI(t, bin, home, "send", "--channel", "ch1", "--name", "alice", "--body", "msg in ch1")
	runCLI(t, bin, home, "send", "--channel", "ch2", "--name", "alice", "--body", "msg in ch2")

	// Recv all channels (no --channel flag).
	stdout, _, code := runCLI(t, bin, home, "recv", "--name", "bob")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "msg in ch1") || !strings.Contains(stdout, "msg in ch2") {
		t.Fatalf("expected messages from both channels: %q", stdout)
	}
	if !strings.Contains(stdout, "#ch1") || !strings.Contains(stdout, "#ch2") {
		t.Fatalf("expected channel headers: %q", stdout)
	}
}

func TestRecvDirectiveWarning(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")
	runCLI(t, bin, home, "send", "--channel", "dev", "--name", "alice", "--body", "do this task")

	// Bob (member, priority 10) should see directive warning since alice (owner, priority 100) is higher.
	stdout, _, code := runCLI(t, bin, home, "recv", "--name", "bob", "--channel", "dev")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "DIRECTIVES") {
		t.Fatalf("expected directive warning for lower-priority member: %q", stdout)
	}
	if !strings.Contains(stdout, "Role: MEMBER") {
		t.Fatalf("expected caller role in header: %q", stdout)
	}
}

func TestPromoteSuccess(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")

	// alice (owner) promotes bob to moderator.
	stdout, _, code := runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "alice", "--target", "bob", "--role", "moderator")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "bob promoted to moderator in #dev") {
		t.Fatalf("unexpected output: %q", stdout)
	}

	// Verify bob is now moderator.
	stdout, _, _ = runCLI(t, bin, home, "members", "--channel", "dev")
	lines := strings.Split(stdout, "\n")
	for _, line := range lines {
		if strings.Contains(line, "bob") && !strings.Contains(line, "moderator") {
			t.Fatalf("bob should be moderator: %q", stdout)
		}
	}
}

func TestPromoteInsufficientRole(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "carol")

	// bob (member) tries to promote carol — should fail.
	_, stderr, code := runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "bob", "--target", "carol", "--role", "moderator")
	if code == 0 {
		t.Fatal("expected non-zero exit for member promoting")
	}
	if !strings.Contains(stderr, "does not have permission") {
		t.Fatalf("expected permission error, got %q", stderr)
	}
}

func TestPromoteInsufficientPriority(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "carol")

	// Promote both bob and carol to moderator via alice (owner).
	runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "alice", "--target", "bob", "--role", "moderator")
	runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "alice", "--target", "carol", "--role", "moderator")

	// bob (moderator, priority 50) tries to promote carol (moderator, priority 50) — should fail (equal priority).
	_, stderr, code := runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "bob", "--target", "carol", "--role", "moderator")
	if code == 0 {
		t.Fatal("expected non-zero exit for equal priority promote")
	}
	if !strings.Contains(stderr, "insufficient priority") {
		t.Fatalf("expected priority error, got %q", stderr)
	}
}

func TestPromoteNonMemberCaller(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")

	// stranger (not a member) tries to promote bob.
	_, stderr, code := runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "stranger", "--target", "bob", "--role", "moderator")
	if code == 0 {
		t.Fatal("expected non-zero exit for non-member caller")
	}
	if !strings.Contains(stderr, "not a member") {
		t.Fatalf("expected 'not a member' error, got %q", stderr)
	}
}

func TestPromoteNonMemberTarget(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")

	// alice tries to promote a non-member.
	_, stderr, code := runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "alice", "--target", "ghost", "--role", "moderator")
	if code == 0 {
		t.Fatal("expected non-zero exit for non-member target")
	}
	if !strings.Contains(stderr, "not a member") {
		t.Fatalf("expected 'not a member' error, got %q", stderr)
	}
}

func TestKickSuccess(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")

	// alice (owner) kicks bob.
	stdout, _, code := runCLI(t, bin, home, "kick", "--channel", "dev", "--name", "alice", "--target", "bob")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "bob kicked from #dev") {
		t.Fatalf("unexpected output: %q", stdout)
	}

	// Verify bob is no longer a member.
	stdout, _, _ = runCLI(t, bin, home, "members", "--channel", "dev")
	if strings.Contains(stdout, "bob") {
		t.Fatalf("bob should not be in members list after kick: %q", stdout)
	}
}

func TestKickInsufficientRole(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "carol")

	// bob (member) tries to kick carol — should fail.
	_, stderr, code := runCLI(t, bin, home, "kick", "--channel", "dev", "--name", "bob", "--target", "carol")
	if code == 0 {
		t.Fatal("expected non-zero exit for member kicking")
	}
	if !strings.Contains(stderr, "does not have permission") {
		t.Fatalf("expected permission error, got %q", stderr)
	}
}

func TestKickInsufficientPriority(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "carol")

	// Promote both to moderator via alice (owner).
	runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "alice", "--target", "bob", "--role", "moderator")
	runCLI(t, bin, home, "promote", "--channel", "dev", "--name", "alice", "--target", "carol", "--role", "moderator")

	// bob (moderator, priority 50) tries to kick carol (moderator, priority 50) — should fail.
	_, stderr, code := runCLI(t, bin, home, "kick", "--channel", "dev", "--name", "bob", "--target", "carol")
	if code == 0 {
		t.Fatal("expected non-zero exit for equal priority kick")
	}
	if !strings.Contains(stderr, "insufficient priority") {
		t.Fatalf("expected priority error, got %q", stderr)
	}
}

func TestKickNonMemberCaller(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")
	runCLI(t, bin, home, "join", "--channel", "dev", "--name", "bob")

	_, stderr, code := runCLI(t, bin, home, "kick", "--channel", "dev", "--name", "stranger", "--target", "bob")
	if code == 0 {
		t.Fatal("expected non-zero exit for non-member caller")
	}
	if !strings.Contains(stderr, "not a member") {
		t.Fatalf("expected 'not a member' error, got %q", stderr)
	}
}

func TestKickNonMemberTarget(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	runCLI(t, bin, home, "channel", "create", "dev", "--name", "alice")

	_, stderr, code := runCLI(t, bin, home, "kick", "--channel", "dev", "--name", "alice", "--target", "ghost")
	if code == 0 {
		t.Fatal("expected non-zero exit for non-member target")
	}
	if !strings.Contains(stderr, "not a member") {
		t.Fatalf("expected 'not a member' error, got %q", stderr)
	}
}

func TestMissingRequiredFlags(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()

	tests := []struct {
		name string
		args []string
	}{
		{"channel create no name", []string{"channel", "create", "ch"}},
		{"join no channel", []string{"join", "--name", "bob"}},
		{"join no name", []string{"join", "--channel", "dev"}},
		{"leave no channel", []string{"leave", "--name", "bob"}},
		{"leave no name", []string{"leave", "--channel", "dev"}},
		{"leave-all no name", []string{"leave-all"}},
		{"send no channel", []string{"send", "--name", "bob", "--body", "hi"}},
		{"send no name", []string{"send", "--channel", "dev", "--body", "hi"}},
		{"send no body", []string{"send", "--channel", "dev", "--name", "bob"}},
		{"recv no name", []string{"recv"}},
		{"members no channel", []string{"members"}},
		{"promote no channel", []string{"promote", "--name", "a", "--target", "b", "--role", "moderator"}},
		{"promote no name", []string{"promote", "--channel", "dev", "--target", "b", "--role", "moderator"}},
		{"promote no target", []string{"promote", "--channel", "dev", "--name", "a", "--role", "moderator"}},
		{"promote no role", []string{"promote", "--channel", "dev", "--name", "a", "--target", "b"}},
		{"kick no channel", []string{"kick", "--name", "a", "--target", "b"}},
		{"kick no name", []string{"kick", "--channel", "dev", "--target", "b"}},
		{"kick no target", []string{"kick", "--channel", "dev", "--name", "a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, code := runCLI(t, bin, home, tt.args...)
			if code == 0 {
				t.Fatalf("expected non-zero exit for missing required flags: %v", tt.args)
			}
		})
	}
}
