package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// openTestDB creates a temporary SQLite database for testing.
func openTestDB(t *testing.T) *DB {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	conn, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if _, err := conn.Exec(schema); err != nil {
		conn.Close()
		t.Fatalf("apply schema: %v", err)
	}
	d := &DB{conn: conn}
	t.Cleanup(func() { d.Close() })
	return d
}

// ---------------------------------------------------------------------------
// Open / Close
// ---------------------------------------------------------------------------

func TestOpen(t *testing.T) {
	// Override HOME so Open() doesn't touch the real database.
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	d, err := Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	// Verify the database file was created.
	dbPath := filepath.Join(dir, ".claude-circle", "messages.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("db file not created: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Channels
// ---------------------------------------------------------------------------

func TestCreateChannel(t *testing.T) {
	d := openTestDB(t)

	if err := d.CreateChannel("general", "alice"); err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}

	// Duplicate should fail.
	if err := d.CreateChannel("general", "bob"); err == nil {
		t.Fatal("expected error creating duplicate channel")
	}
}

func TestListChannels(t *testing.T) {
	d := openTestDB(t)

	// Empty list.
	channels, err := d.ListChannels()
	if err != nil {
		t.Fatalf("ListChannels: %v", err)
	}
	if len(channels) != 0 {
		t.Fatalf("expected 0 channels, got %d", len(channels))
	}

	d.CreateChannel("alpha", "alice")
	d.CreateChannel("beta", "bob")

	channels, err = d.ListChannels()
	if err != nil {
		t.Fatalf("ListChannels: %v", err)
	}
	if len(channels) != 2 {
		t.Fatalf("expected 2 channels, got %d", len(channels))
	}
	if channels[0].Name != "alpha" || channels[1].Name != "beta" {
		t.Fatalf("unexpected channel order: %v, %v", channels[0].Name, channels[1].Name)
	}
}

func TestGetChannel(t *testing.T) {
	d := openTestDB(t)

	// Not found returns nil.
	ch, err := d.GetChannel("nope")
	if err != nil {
		t.Fatalf("GetChannel: %v", err)
	}
	if ch != nil {
		t.Fatal("expected nil for missing channel")
	}

	d.CreateChannel("dev", "alice")
	ch, err = d.GetChannel("dev")
	if err != nil {
		t.Fatalf("GetChannel: %v", err)
	}
	if ch == nil {
		t.Fatal("expected channel, got nil")
	}
	if ch.Name != "dev" || ch.CreatedBy != "alice" {
		t.Fatalf("unexpected channel: %+v", ch)
	}
}

// ---------------------------------------------------------------------------
// Members
// ---------------------------------------------------------------------------

func TestJoin(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	if err := d.Join("dev", "bob", "sess1", "/home/bob", "do stuff"); err != nil {
		t.Fatalf("Join: %v", err)
	}

	m, _ := d.GetMember("dev", "bob")
	if m.Role != "member" || m.Priority != PriorityMember {
		t.Fatalf("expected member/10, got %s/%d", m.Role, m.Priority)
	}

	// Joining again should update session/cwd/task but keep role as member.
	if err := d.Join("dev", "bob", "sess2", "/home/bob/new", "new task"); err != nil {
		t.Fatalf("Join upsert: %v", err)
	}

	m, _ = d.GetMember("dev", "bob")
	if m.SessionID != "sess2" || m.Cwd != "/home/bob/new" || m.Task != "new task" {
		t.Fatalf("upsert did not update: %+v", m)
	}
	if m.Role != "member" || m.Priority != PriorityMember {
		t.Fatalf("join should not change role: got %s/%d", m.Role, m.Priority)
	}
}

func TestJoinDoesNotDowngradeOwner(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")
	d.AddOwner("dev", "alice", "s1", "/a")

	// Re-joining as member should not downgrade owner.
	if err := d.Join("dev", "alice", "s2", "/a/new", "some task"); err != nil {
		t.Fatalf("Join: %v", err)
	}

	m, _ := d.GetMember("dev", "alice")
	if m.Role != "owner" || m.Priority != PriorityOwner {
		t.Fatalf("expected owner/100, got %s/%d", m.Role, m.Priority)
	}
	// Non-role fields should be updated.
	if m.SessionID != "s2" || m.Cwd != "/a/new" || m.Task != "some task" {
		t.Fatalf("non-role fields not updated: %+v", m)
	}
}

func TestAddOwner(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	if err := d.AddOwner("dev", "alice", "s1", "/a"); err != nil {
		t.Fatalf("AddOwner: %v", err)
	}

	m, _ := d.GetMember("dev", "alice")
	if m.Role != "owner" || m.Priority != PriorityOwner {
		t.Fatalf("expected owner/100, got %s/%d", m.Role, m.Priority)
	}
}

func TestLeave(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")
	d.Join("dev", "bob", "s1", "", "")

	if err := d.Leave("dev", "bob"); err != nil {
		t.Fatalf("Leave: %v", err)
	}

	m, _ := d.GetMember("dev", "bob")
	if m != nil {
		t.Fatal("expected member to be removed")
	}
}

func TestLeaveAll(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("ch1", "alice")
	d.CreateChannel("ch2", "alice")
	d.Join("ch1", "bob", "s1", "", "")
	d.Join("ch2", "bob", "s1", "", "")

	if err := d.LeaveAll("bob"); err != nil {
		t.Fatalf("LeaveAll: %v", err)
	}

	memberships, _ := d.GetMemberships("bob")
	if len(memberships) != 0 {
		t.Fatalf("expected 0 memberships, got %d", len(memberships))
	}
}

func TestGetMembers(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")
	d.AddOwner("dev", "alice", "s1", "/a")
	d.Join("dev", "bob", "s2", "/b", "")
	d.addMember("dev", "carol", "s3", "moderator", PriorityModerator, "/c", "")

	members, err := d.GetMembers("dev")
	if err != nil {
		t.Fatalf("GetMembers: %v", err)
	}
	if len(members) != 3 {
		t.Fatalf("expected 3 members, got %d", len(members))
	}
	// Should be ordered by priority DESC: owner(100), moderator(50), member(10).
	if members[0].InstanceName != "alice" || members[1].InstanceName != "carol" || members[2].InstanceName != "bob" {
		t.Fatalf("unexpected member order: %v, %v, %v",
			members[0].InstanceName, members[1].InstanceName, members[2].InstanceName)
	}
}

func TestGetMember(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	// Not found.
	m, err := d.GetMember("dev", "nobody")
	if err != nil {
		t.Fatalf("GetMember: %v", err)
	}
	if m != nil {
		t.Fatal("expected nil for missing member")
	}

	d.Join("dev", "bob", "s1", "/bob", "")
	m, err = d.GetMember("dev", "bob")
	if err != nil {
		t.Fatalf("GetMember: %v", err)
	}
	if m == nil || m.InstanceName != "bob" || m.Role != "member" {
		t.Fatalf("unexpected member: %+v", m)
	}
}

func TestGetAllMembers(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("ch1", "alice")
	d.CreateChannel("ch2", "alice")
	d.Join("ch1", "bob", "s1", "", "")
	d.Join("ch2", "bob", "s1", "", "")
	d.Join("ch1", "carol", "s2", "", "")

	members, err := d.GetAllMembers()
	if err != nil {
		t.Fatalf("GetAllMembers: %v", err)
	}
	if len(members) != 3 {
		t.Fatalf("expected 3 members, got %d", len(members))
	}

	// Should be ordered by instance_name, channel_name.
	if members[0].InstanceName != "bob" || members[0].ChannelName != "ch1" {
		t.Fatalf("unexpected first member: %+v", members[0])
	}
	if members[1].InstanceName != "bob" || members[1].ChannelName != "ch2" {
		t.Fatalf("unexpected second member: %+v", members[1])
	}
	if members[2].InstanceName != "carol" || members[2].ChannelName != "ch1" {
		t.Fatalf("unexpected third member: %+v", members[2])
	}

	// Empty DB should return empty slice.
	d2 := openTestDB(t)
	members, err = d2.GetAllMembers()
	if err != nil {
		t.Fatalf("GetAllMembers empty: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("expected 0 members, got %d", len(members))
	}
}

func TestGetMemberships(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("ch1", "alice")
	d.CreateChannel("ch2", "alice")
	d.Join("ch1", "bob", "s1", "", "")
	d.Join("ch2", "bob", "s1", "", "")

	memberships, err := d.GetMemberships("bob")
	if err != nil {
		t.Fatalf("GetMemberships: %v", err)
	}
	if len(memberships) != 2 {
		t.Fatalf("expected 2 memberships, got %d", len(memberships))
	}
}

func TestPromote(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")
	d.Join("dev", "bob", "s1", "", "")

	if err := d.Promote("dev", "bob", "moderator"); err != nil {
		t.Fatalf("Promote: %v", err)
	}

	m, _ := d.GetMember("dev", "bob")
	if m.Role != "moderator" || m.Priority != PriorityModerator {
		t.Fatalf("expected moderator/50, got %s/%d", m.Role, m.Priority)
	}

	// Invalid role.
	if err := d.Promote("dev", "bob", "superadmin"); err == nil {
		t.Fatal("expected error for invalid role")
	}

	// Non-existent member.
	if err := d.Promote("dev", "nobody", "moderator"); err == nil {
		t.Fatal("expected error for missing member")
	}
}

func TestKick(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")
	d.Join("dev", "bob", "s1", "", "")

	if err := d.Kick("dev", "bob"); err != nil {
		t.Fatalf("Kick: %v", err)
	}

	m, _ := d.GetMember("dev", "bob")
	if m != nil {
		t.Fatal("expected member to be removed after kick")
	}

	// Kicking non-existent member should error.
	if err := d.Kick("dev", "nobody"); err == nil {
		t.Fatal("expected error kicking missing member")
	}
}

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

func TestSendAndRecv(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")
	d.AddOwner("dev", "alice", "s1", "")
	d.Join("dev", "bob", "s2", "", "")

	// Send messages.
	d.Send("dev", "alice", "hello")
	d.Send("dev", "alice", "world")

	// Bob receives both.
	msgs, err := d.Recv("dev", "bob")
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Body != "hello" || msgs[1].Body != "world" {
		t.Fatalf("unexpected message bodies: %q, %q", msgs[0].Body, msgs[1].Body)
	}
	if msgs[0].FromName != "alice" {
		t.Fatalf("expected from_name %q, got %q", "alice", msgs[0].FromName)
	}

	// Second recv should return nothing (cursor advanced).
	msgs, err = d.Recv("dev", "bob")
	if err != nil {
		t.Fatalf("Recv second: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("expected 0 messages on second recv, got %d", len(msgs))
	}

	// New message should be received.
	d.Send("dev", "alice", "new msg")
	msgs, err = d.Recv("dev", "bob")
	if err != nil {
		t.Fatalf("Recv third: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Body != "new msg" {
		t.Fatalf("unexpected: %+v", msgs)
	}
}

func TestRecvAll(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("ch1", "alice")
	d.CreateChannel("ch2", "alice")
	d.Join("ch1", "bob", "s1", "", "")
	d.Join("ch2", "bob", "s1", "", "")

	d.Send("ch1", "alice", "msg in ch1")
	d.Send("ch2", "alice", "msg in ch2")

	result, err := d.RecvAll("bob")
	if err != nil {
		t.Fatalf("RecvAll: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected messages in 2 channels, got %d", len(result))
	}
	if len(result["ch1"]) != 1 || result["ch1"][0].Body != "msg in ch1" {
		t.Fatalf("unexpected ch1 messages: %+v", result["ch1"])
	}
	if len(result["ch2"]) != 1 || result["ch2"][0].Body != "msg in ch2" {
		t.Fatalf("unexpected ch2 messages: %+v", result["ch2"])
	}

	// Second call returns empty map.
	result, err = d.RecvAll("bob")
	if err != nil {
		t.Fatalf("RecvAll second: %v", err)
	}
	if len(result) != 0 {
		t.Fatalf("expected empty result on second RecvAll, got %d channels", len(result))
	}
}

func TestRecvAllNoMemberships(t *testing.T) {
	d := openTestDB(t)

	result, err := d.RecvAll("nobody")
	if err != nil {
		t.Fatalf("RecvAll: %v", err)
	}
	if len(result) != 0 {
		t.Fatalf("expected empty result, got %d", len(result))
	}
}

// ---------------------------------------------------------------------------
// DeleteChannel
// ---------------------------------------------------------------------------

func TestDeleteChannel(t *testing.T) {
	d := openTestDB(t)

	// Setup: channel with members, messages, and read cursors.
	d.CreateChannel("dev", "alice")
	d.AddOwner("dev", "alice", "s1", "/a")
	d.Join("dev", "bob", "s2", "/b", "")
	d.Send("dev", "alice", "hello")
	d.Send("dev", "bob", "world")
	d.Recv("dev", "bob") // creates a read cursor

	// Delete the channel.
	if err := d.DeleteChannel("dev"); err != nil {
		t.Fatalf("DeleteChannel: %v", err)
	}

	// Channel should be gone.
	ch, err := d.GetChannel("dev")
	if err != nil {
		t.Fatalf("GetChannel: %v", err)
	}
	if ch != nil {
		t.Fatal("expected channel to be deleted")
	}

	// Members should be gone.
	members, err := d.GetMembers("dev")
	if err != nil {
		t.Fatalf("GetMembers: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("expected 0 members, got %d", len(members))
	}

	// Deleting non-existent channel should error.
	if err := d.DeleteChannel("nope"); err == nil {
		t.Fatal("expected error deleting non-existent channel")
	}
}

func TestDeleteChannelIfEmpty(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	// Empty channel should be deletable.
	if err := d.DeleteChannelIfEmpty("dev"); err != nil {
		t.Fatalf("DeleteChannelIfEmpty: %v", err)
	}

	// Verify it's gone.
	ch, _ := d.GetChannel("dev")
	if ch != nil {
		t.Fatal("expected channel to be deleted")
	}

	// Channel with members should not be deletable.
	d.CreateChannel("dev2", "alice")
	d.Join("dev2", "bob", "s1", "", "")
	if err := d.DeleteChannelIfEmpty("dev2"); err == nil {
		t.Fatal("expected error deleting non-empty channel")
	}

	// Non-existent channel.
	if err := d.DeleteChannelIfEmpty("nope"); err == nil {
		t.Fatal("expected error deleting non-existent channel")
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func TestRolePriority(t *testing.T) {
	tests := []struct {
		role     string
		priority int
		wantErr  bool
	}{
		{"owner", PriorityOwner, false},
		{"moderator", PriorityModerator, false},
		{"member", PriorityMember, false},
		{"admin", 0, true},
		{"", 0, true},
	}

	for _, tt := range tests {
		p, err := rolePriority(tt.role)
		if tt.wantErr {
			if err == nil {
				t.Errorf("rolePriority(%q): expected error", tt.role)
			}
			continue
		}
		if err != nil {
			t.Errorf("rolePriority(%q): %v", tt.role, err)
			continue
		}
		if p != tt.priority {
			t.Errorf("rolePriority(%q) = %d, want %d", tt.role, p, tt.priority)
		}
	}
}

// ---------------------------------------------------------------------------
// Edge cases
// ---------------------------------------------------------------------------

func TestJoinNullCwd(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	// Join with empty cwd — should store as empty string, not cause NULL scan issues.
	if err := d.Join("dev", "bob", "s1", "", ""); err != nil {
		t.Fatalf("Join with empty cwd: %v", err)
	}

	m, err := d.GetMember("dev", "bob")
	if err != nil {
		t.Fatalf("GetMember: %v", err)
	}
	if m.Cwd != "" {
		t.Fatalf("expected empty cwd, got %q", m.Cwd)
	}
}

func TestRecvNoMessages(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	// Recv on channel with no messages should return empty slice (not error).
	msgs, err := d.Recv("dev", "bob")
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("expected 0 messages, got %d", len(msgs))
	}
}

func TestLeaveNonexistent(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	// Leave when not a member should not error (DELETE affects 0 rows).
	if err := d.Leave("dev", "nobody"); err != nil {
		t.Fatalf("Leave non-member: %v", err)
	}
}
