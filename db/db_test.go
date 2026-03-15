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

func TestAddMember(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	if err := d.AddMember("dev", "bob", "sess1", "member", PriorityMember, "/home/bob", "do stuff"); err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	m, _ := d.GetMember("dev", "bob")
	if m.Role != "member" || m.Priority != PriorityMember {
		t.Fatalf("expected member/10, got %s/%d", m.Role, m.Priority)
	}

	// Upsert should update fields.
	if err := d.AddMember("dev", "bob", "sess2", "member", PriorityMember, "/home/bob/new", "new task"); err != nil {
		t.Fatalf("AddMember upsert: %v", err)
	}

	m, _ = d.GetMember("dev", "bob")
	if m.SessionID != "sess2" || m.Cwd != "/home/bob/new" || m.Task != "new task" {
		t.Fatalf("upsert did not update: %+v", m)
	}
}

func TestAddMemberOwner(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	if err := d.AddMember("dev", "alice", "s1", "owner", PriorityOwner, "/a", ""); err != nil {
		t.Fatalf("AddMember owner: %v", err)
	}

	m, _ := d.GetMember("dev", "alice")
	if m.Role != "owner" || m.Priority != PriorityOwner {
		t.Fatalf("expected owner/100, got %s/%d", m.Role, m.Priority)
	}
}

func TestLeaveAll(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("ch1", "alice")
	d.CreateChannel("ch2", "alice")
	d.AddMember("ch1", "bob", "s1", "member", PriorityMember, "", "")
	d.AddMember("ch2", "bob", "s1", "member", PriorityMember, "", "")

	if err := d.LeaveAll("bob"); err != nil {
		t.Fatalf("LeaveAll: %v", err)
	}

	m1, _ := d.GetMember("ch1", "bob")
	m2, _ := d.GetMember("ch2", "bob")
	if m1 != nil || m2 != nil {
		t.Fatal("expected bob to be removed from all channels")
	}
}

func TestGetMembers(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")
	d.AddMember("dev", "alice", "s1", "owner", PriorityOwner, "/a", "")
	d.AddMember("dev", "bob", "s2", "member", PriorityMember, "/b", "")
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

	d.AddMember("dev", "bob", "s1", "member", PriorityMember, "/bob", "")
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
	d.AddMember("ch1", "bob", "s1", "member", PriorityMember, "", "")
	d.AddMember("ch2", "bob", "s1", "member", PriorityMember, "", "")
	d.AddMember("ch1", "carol", "s2", "member", PriorityMember, "", "")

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

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

func TestSendAndRecv(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")
	d.AddMember("dev", "alice", "s1", "owner", PriorityOwner, "", "")
	d.AddMember("dev", "bob", "s2", "member", PriorityMember, "", "")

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
	d.AddMember("ch1", "bob", "s1", "member", PriorityMember, "", "")
	d.AddMember("ch2", "bob", "s1", "member", PriorityMember, "", "")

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
	d.AddMember("dev", "alice", "s1", "owner", PriorityOwner, "/a", "")
	d.AddMember("dev", "bob", "s2", "member", PriorityMember, "/b", "")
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
	d.AddMember("dev2", "bob", "s1", "member", PriorityMember, "", "")
	if err := d.DeleteChannelIfEmpty("dev2"); err == nil {
		t.Fatal("expected error deleting non-empty channel")
	}

	// Non-existent channel.
	if err := d.DeleteChannelIfEmpty("nope"); err == nil {
		t.Fatal("expected error deleting non-existent channel")
	}
}

// ---------------------------------------------------------------------------
// Edge cases
// ---------------------------------------------------------------------------

func TestAddMemberNullCwd(t *testing.T) {
	d := openTestDB(t)
	d.CreateChannel("dev", "alice")

	// AddMember with empty cwd — should store as empty string, not cause NULL scan issues.
	if err := d.AddMember("dev", "bob", "s1", "member", PriorityMember, "", ""); err != nil {
		t.Fatalf("AddMember with empty cwd: %v", err)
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
