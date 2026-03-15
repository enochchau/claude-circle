package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Priority constants for member roles.
const (
	PriorityOwner     = 100
	PriorityModerator = 50
	PriorityMember    = 10
)

// DB wraps a SQLite database connection for claude-circle message passing.
type DB struct {
	conn *sql.DB
}

// Channel represents a communication channel.
type Channel struct {
	Name      string
	Topic     string
	CreatedBy string
	CreatedAt time.Time
}

// Member represents a channel membership.
type Member struct {
	ChannelName  string
	InstanceName string
	SessionID    string
	Role         string
	Priority     int
	Cwd          string
	Task         string
	JoinedAt     time.Time
}

// Message represents a message sent to a channel.
type Message struct {
	ID          int64
	ChannelName string
	FromName    string
	Body        string
	CreatedAt   time.Time
}

const schema = `
CREATE TABLE IF NOT EXISTS channels (
    name       TEXT PRIMARY KEY,
    topic      TEXT DEFAULT '',
    created_by TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS members (
    channel_name  TEXT NOT NULL REFERENCES channels(name),
    instance_name TEXT NOT NULL,
    session_id    TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'member' CHECK(role IN ('owner','moderator','member')),
    priority      INTEGER NOT NULL DEFAULT 10,
    cwd           TEXT,
    task          TEXT DEFAULT '',
    joined_at     DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (channel_name, instance_name)
);

CREATE TABLE IF NOT EXISTS messages (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    channel_name TEXT NOT NULL REFERENCES channels(name),
    from_name    TEXT NOT NULL,
    body         TEXT NOT NULL,
    created_at   DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS read_cursors (
    channel_name  TEXT NOT NULL,
    instance_name TEXT NOT NULL,
    last_read_id  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (channel_name, instance_name)
);
`

// Open opens (or creates) the claude-circle SQLite database at ~/.claude-circle/messages.db.
// It enables WAL mode and foreign keys.
func Open() (*DB, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("get home dir: %w", err)
	}

	dir := filepath.Join(home, ".claude-circle")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	dbPath := filepath.Join(dir, "messages.db")
	conn, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if _, err := conn.Exec(schema); err != nil {
		conn.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}

	// Migration: add task column if it doesn't exist.
	_, _ = conn.Exec("ALTER TABLE members ADD COLUMN task TEXT DEFAULT ''")

	return &DB{conn: conn}, nil
}

// Close closes the underlying database connection.
func (d *DB) Close() error {
	return d.conn.Close()
}

// ---------------------------------------------------------------------------
// Channels
// ---------------------------------------------------------------------------

// CreateChannel creates a new channel with the given name and creator.
func (d *DB) CreateChannel(name, createdBy string) error {
	_, err := d.conn.Exec(
		"INSERT INTO channels (name, created_by) VALUES (?, ?)",
		name, createdBy,
	)
	if err != nil {
		return fmt.Errorf("create channel %q: %w", name, err)
	}
	return nil
}

// ListChannels returns all channels ordered by creation time.
func (d *DB) ListChannels() ([]Channel, error) {
	rows, err := d.conn.Query("SELECT name, topic, created_by, created_at FROM channels ORDER BY created_at")
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	defer rows.Close()

	var channels []Channel
	for rows.Next() {
		var ch Channel
		if err := rows.Scan(&ch.Name, &ch.Topic, &ch.CreatedBy, &ch.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan channel: %w", err)
		}
		channels = append(channels, ch)
	}
	return channels, rows.Err()
}

// GetChannel returns a single channel by name, or nil if not found.
func (d *DB) GetChannel(name string) (*Channel, error) {
	var ch Channel
	err := d.conn.QueryRow(
		"SELECT name, topic, created_by, created_at FROM channels WHERE name = ?",
		name,
	).Scan(&ch.Name, &ch.Topic, &ch.CreatedBy, &ch.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get channel %q: %w", name, err)
	}
	return &ch, nil
}

// ---------------------------------------------------------------------------
// Members
// ---------------------------------------------------------------------------

// Join adds an instance to a channel as a "member". If already a member with a
// higher role (owner/moderator), only non-role fields are updated.
// Use addMember for internal joins that need to set arbitrary roles (e.g. owner).
func (d *DB) Join(channelName, instanceName, sessionID string, cwd string, task string) error {
	// Don't allow re-join to downgrade an existing owner/moderator.
	existing, err := d.GetMember(channelName, instanceName)
	if err != nil {
		return fmt.Errorf("check existing membership: %w", err)
	}
	if existing != nil && (existing.Role == "owner" || existing.Role == "moderator") {
		// Update non-role fields only.
		_, err := d.conn.Exec(`
			UPDATE members SET session_id = ?, cwd = ?, task = ?
			WHERE channel_name = ? AND instance_name = ?
		`, sessionID, cwd, task, channelName, instanceName)
		if err != nil {
			return fmt.Errorf("update %q in %q: %w", instanceName, channelName, err)
		}
		return nil
	}

	return d.addMember(channelName, instanceName, sessionID, "member", PriorityMember, cwd, task)
}

// addMember is an internal method that inserts or updates a member with any role.
// Used by CreateChannel (owner) and Promote.
func (d *DB) addMember(channelName, instanceName, sessionID, role string, priority int, cwd string, task string) error {
	_, err := d.conn.Exec(`
		INSERT INTO members (channel_name, instance_name, session_id, role, priority, cwd, task)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (channel_name, instance_name) DO UPDATE SET
			session_id = excluded.session_id,
			role       = excluded.role,
			priority   = excluded.priority,
			cwd        = excluded.cwd,
			task       = excluded.task
	`, channelName, instanceName, sessionID, role, priority, cwd, task)
	if err != nil {
		return fmt.Errorf("add member %q in %q: %w", instanceName, channelName, err)
	}
	return nil
}

// AddOwner adds an instance to a channel as the owner. This should only be
// called during channel creation.
func (d *DB) AddOwner(channelName, instanceName, sessionID, cwd string) error {
	return d.addMember(channelName, instanceName, sessionID, "owner", PriorityOwner, cwd, "")
}

// AddMember adds an instance to a channel with the specified role and priority.
func (d *DB) AddMember(channelName, instanceName, sessionID, role string, priority int, cwd, task string) error {
	return d.addMember(channelName, instanceName, sessionID, role, priority, cwd, task)
}

// Leave removes an instance from a channel.
func (d *DB) Leave(channelName, instanceName string) error {
	_, err := d.conn.Exec(
		"DELETE FROM members WHERE channel_name = ? AND instance_name = ?",
		channelName, instanceName,
	)
	if err != nil {
		return fmt.Errorf("leave %q from %q: %w", instanceName, channelName, err)
	}
	return nil
}

// LeaveAll removes an instance from all channels.
func (d *DB) LeaveAll(instanceName string) error {
	_, err := d.conn.Exec(
		"DELETE FROM members WHERE instance_name = ?",
		instanceName,
	)
	if err != nil {
		return fmt.Errorf("leave all for %q: %w", instanceName, err)
	}
	return nil
}

// GetMembers returns all members of a channel ordered by priority descending.
func (d *DB) GetMembers(channelName string) ([]Member, error) {
	rows, err := d.conn.Query(`
		SELECT channel_name, instance_name, session_id, role, priority, cwd, task, joined_at
		FROM members
		WHERE channel_name = ?
		ORDER BY priority DESC, joined_at
	`, channelName)
	if err != nil {
		return nil, fmt.Errorf("get members of %q: %w", channelName, err)
	}
	defer rows.Close()
	return scanMembers(rows)
}

// GetMember returns a single member record, or nil if not found.
func (d *DB) GetMember(channelName, instanceName string) (*Member, error) {
	var m Member
	var cwd, task sql.NullString
	err := d.conn.QueryRow(`
		SELECT channel_name, instance_name, session_id, role, priority, cwd, task, joined_at
		FROM members
		WHERE channel_name = ? AND instance_name = ?
	`, channelName, instanceName).Scan(
		&m.ChannelName, &m.InstanceName, &m.SessionID, &m.Role, &m.Priority, &cwd, &task, &m.JoinedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get member %q in %q: %w", instanceName, channelName, err)
	}
	m.Cwd = cwd.String
	m.Task = task.String
	return &m, nil
}

// GetAllMembers returns all members across all channels.
func (d *DB) GetAllMembers() ([]Member, error) {
	rows, err := d.conn.Query(`
		SELECT channel_name, instance_name, session_id, role, priority, cwd, task, joined_at
		FROM members
		ORDER BY instance_name, channel_name
	`)
	if err != nil {
		return nil, fmt.Errorf("get all members: %w", err)
	}
	defer rows.Close()
	return scanMembers(rows)
}

// GetMemberships returns all channels an instance belongs to.
func (d *DB) GetMemberships(instanceName string) ([]Member, error) {
	rows, err := d.conn.Query(`
		SELECT channel_name, instance_name, session_id, role, priority, cwd, task, joined_at
		FROM members
		WHERE instance_name = ?
		ORDER BY joined_at
	`, instanceName)
	if err != nil {
		return nil, fmt.Errorf("get memberships for %q: %w", instanceName, err)
	}
	defer rows.Close()
	return scanMembers(rows)
}

// Promote changes a member's role and updates priority accordingly.
// Role priority: owner=100, moderator=50, member=10.
func (d *DB) Promote(channelName, instanceName, newRole string) error {
	priority, err := rolePriority(newRole)
	if err != nil {
		return err
	}

	res, err := d.conn.Exec(`
		UPDATE members SET role = ?, priority = ?
		WHERE channel_name = ? AND instance_name = ?
	`, newRole, priority, channelName, instanceName)
	if err != nil {
		return fmt.Errorf("promote %q in %q: %w", instanceName, channelName, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected for promote %q in %q: %w", instanceName, channelName, err)
	}
	if n == 0 {
		return fmt.Errorf("member %q not found in channel %q", instanceName, channelName)
	}
	return nil
}

// Kick removes a member from a channel (alias for Leave with existence check).
func (d *DB) Kick(channelName, instanceName string) error {
	res, err := d.conn.Exec(
		"DELETE FROM members WHERE channel_name = ? AND instance_name = ?",
		channelName, instanceName,
	)
	if err != nil {
		return fmt.Errorf("kick %q from %q: %w", instanceName, channelName, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected for kick %q from %q: %w", instanceName, channelName, err)
	}
	if n == 0 {
		return fmt.Errorf("member %q not found in channel %q", instanceName, channelName)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

// Send inserts a new message into the given channel.
func (d *DB) Send(channelName, fromName, body string) error {
	_, err := d.conn.Exec(
		"INSERT INTO messages (channel_name, from_name, body) VALUES (?, ?, ?)",
		channelName, fromName, body,
	)
	if err != nil {
		return fmt.Errorf("send message in %q: %w", channelName, err)
	}
	return nil
}

// Recv atomically reads unread messages for an instance in a channel and
// advances the read cursor. Returns the new messages.
func (d *DB) Recv(channelName, instanceName string) ([]Message, error) {
	tx, err := d.conn.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin recv tx: %w", err)
	}
	defer tx.Rollback()

	// Get current cursor (0 if no row exists).
	var lastReadID int64
	err = tx.QueryRow(`
		SELECT last_read_id FROM read_cursors
		WHERE channel_name = ? AND instance_name = ?
	`, channelName, instanceName).Scan(&lastReadID)
	if err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("get cursor: %w", err)
	}

	// Fetch unread messages.
	rows, err := tx.Query(`
		SELECT id, channel_name, from_name, body, created_at
		FROM messages
		WHERE channel_name = ? AND id > ?
		ORDER BY id
	`, channelName, lastReadID)
	if err != nil {
		return nil, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	var messages []Message
	var maxID int64
	for rows.Next() {
		var msg Message
		if err := rows.Scan(&msg.ID, &msg.ChannelName, &msg.FromName, &msg.Body, &msg.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		if msg.ID > maxID {
			maxID = msg.ID
		}
		messages = append(messages, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages: %w", err)
	}

	// Advance cursor if we read anything.
	if maxID > lastReadID {
		_, err = tx.Exec(`
			INSERT INTO read_cursors (channel_name, instance_name, last_read_id)
			VALUES (?, ?, ?)
			ON CONFLICT (channel_name, instance_name) DO UPDATE SET
				last_read_id = excluded.last_read_id
		`, channelName, instanceName, maxID)
		if err != nil {
			return nil, fmt.Errorf("update cursor: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit recv tx: %w", err)
	}

	return messages, nil
}

// RecvAll reads unread messages across all channels the instance belongs to
// in a single atomic transaction. Returns a map of channel name to messages.
func (d *DB) RecvAll(instanceName string) (map[string][]Message, error) {
	tx, err := d.conn.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin recv-all tx: %w", err)
	}
	defer tx.Rollback()

	// Query memberships inside the transaction for consistency.
	rows, err := tx.Query(`
		SELECT channel_name FROM members
		WHERE instance_name = ?
		ORDER BY joined_at
	`, instanceName)
	if err != nil {
		return nil, fmt.Errorf("get memberships for %q: %w", instanceName, err)
	}
	var channelNames []string
	for rows.Next() {
		var ch string
		if err := rows.Scan(&ch); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan membership: %w", err)
		}
		channelNames = append(channelNames, ch)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate memberships: %w", err)
	}
	rows.Close()

	if len(channelNames) == 0 {
		return nil, nil
	}

	result := make(map[string][]Message)
	for _, channelName := range channelNames {
		// Get current cursor.
		var lastReadID int64
		err := tx.QueryRow(`
			SELECT last_read_id FROM read_cursors
			WHERE channel_name = ? AND instance_name = ?
		`, channelName, instanceName).Scan(&lastReadID)
		if err != nil && err != sql.ErrNoRows {
			return nil, fmt.Errorf("get cursor for %q: %w", channelName, err)
		}

		// Fetch unread messages.
		msgRows, err := tx.Query(`
			SELECT id, channel_name, from_name, body, created_at
			FROM messages
			WHERE channel_name = ? AND id > ?
			ORDER BY id
		`, channelName, lastReadID)
		if err != nil {
			return nil, fmt.Errorf("query messages in %q: %w", channelName, err)
		}

		var messages []Message
		var maxID int64
		for msgRows.Next() {
			var msg Message
			if err := msgRows.Scan(&msg.ID, &msg.ChannelName, &msg.FromName, &msg.Body, &msg.CreatedAt); err != nil {
				msgRows.Close()
				return nil, fmt.Errorf("scan message: %w", err)
			}
			if msg.ID > maxID {
				maxID = msg.ID
			}
			messages = append(messages, msg)
		}
		if err := msgRows.Err(); err != nil {
			msgRows.Close()
			return nil, fmt.Errorf("iterate messages in %q: %w", channelName, err)
		}
		msgRows.Close()

		// Advance cursor if we read anything.
		if maxID > lastReadID {
			_, err = tx.Exec(`
				INSERT INTO read_cursors (channel_name, instance_name, last_read_id)
				VALUES (?, ?, ?)
				ON CONFLICT (channel_name, instance_name) DO UPDATE SET
					last_read_id = excluded.last_read_id
			`, channelName, instanceName, maxID)
			if err != nil {
				return nil, fmt.Errorf("update cursor for %q: %w", channelName, err)
			}
		}

		if len(messages) > 0 {
			result[channelName] = messages
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit recv-all tx: %w", err)
	}

	return result, nil
}

// DeleteChannel transactionally deletes a channel and all associated data.
// Returns an error if the channel does not exist.
func (d *DB) DeleteChannel(name string) error {
	return d.deleteChannel(name, false)
}

// DeleteChannelIfEmpty transactionally deletes a channel only if it has no members.
// Returns an error if the channel has members or does not exist.
func (d *DB) DeleteChannelIfEmpty(name string) error {
	return d.deleteChannel(name, true)
}

func (d *DB) deleteChannel(name string, requireEmpty bool) error {
	tx, err := d.conn.Begin()
	if err != nil {
		return fmt.Errorf("begin delete channel tx: %w", err)
	}
	defer tx.Rollback()

	// Verify channel exists.
	var exists int
	err = tx.QueryRow("SELECT 1 FROM channels WHERE name = ?", name).Scan(&exists)
	if err == sql.ErrNoRows {
		return fmt.Errorf("channel %q not found", name)
	}
	if err != nil {
		return fmt.Errorf("check channel %q: %w", name, err)
	}

	if requireEmpty {
		var memberCount int
		err = tx.QueryRow("SELECT COUNT(*) FROM members WHERE channel_name = ?", name).Scan(&memberCount)
		if err != nil {
			return fmt.Errorf("count members of %q: %w", name, err)
		}
		if memberCount > 0 {
			return fmt.Errorf("channel %q has %d member(s) — cannot delete", name, memberCount)
		}
	}

	// Delete in dependency order: read_cursors → messages → members → channel.
	for _, stmt := range []string{
		"DELETE FROM read_cursors WHERE channel_name = ?",
		"DELETE FROM messages WHERE channel_name = ?",
		"DELETE FROM members WHERE channel_name = ?",
		"DELETE FROM channels WHERE name = ?",
	} {
		if _, err := tx.Exec(stmt, name); err != nil {
			return fmt.Errorf("delete channel %q: %w", name, err)
		}
	}

	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// scanMembers iterates rows and returns a slice of Member values.
func scanMembers(rows *sql.Rows) ([]Member, error) {
	var members []Member
	for rows.Next() {
		var m Member
		var cwd, task sql.NullString
		if err := rows.Scan(&m.ChannelName, &m.InstanceName, &m.SessionID, &m.Role, &m.Priority, &cwd, &task, &m.JoinedAt); err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		m.Cwd = cwd.String
		m.Task = task.String
		members = append(members, m)
	}
	return members, rows.Err()
}

func rolePriority(role string) (int, error) {
	switch role {
	case "owner":
		return PriorityOwner, nil
	case "moderator":
		return PriorityModerator, nil
	case "member":
		return PriorityMember, nil
	default:
		return 0, fmt.Errorf("invalid role %q: must be owner, moderator, or member", role)
	}
}
