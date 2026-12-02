// Package store is the SQLite persistence layer for Locksmith.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const schemaVersion = 11

// Store is the SQLite-backed persistence layer.
type Store struct {
	db *sql.DB
}

// Credential is one member's encrypted ChastiSafe developer code. Secret is
// ciphertext; the store never sees or returns a plaintext code.
type Credential struct {
	DiscordUserID  string
	ChastiSafeID   string
	ChastiSafeUser string
	Secret         []byte
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Notification is one member's watch on a lock: the draw schedule state and
// the check-in reminder stage. Reads return it whole; writes go through the
// intent methods below, so a caller cannot overwrite a field it does not own.
type Notification struct {
	DiscordUserID  string
	LockID         string
	LastDraws      string
	LastPicks      int
	LastNotifiedAt time.Time
	NextCheckAt    time.Time
	CreatedAt      time.Time

	// CheckinDueAt is the check-in moment the reminder state refers to.
	CheckinDueAt time.Time
	// CheckinStage is the last reminder sent for that moment: "lead",
	// "final", or "overdue". Empty means no reminder yet.
	CheckinStage string

	// FreezeStartAt is the log timestamp of the freeze being tracked. Zero
	// means no freeze is pending a draw notification.
	FreezeStartAt time.Time
	// FreezePingAt is when the guaranteed freeze notification is due. Zero
	// means no ping is pending for the tracked freeze.
	FreezePingAt time.Time

	// KeyholderSeenAt is the log timestamp up to which keyholder changes have
	// been handled. Zero means the marker has not been set yet.
	KeyholderSeenAt time.Time
}

// Watch starts or refreshes a member's draw subscription for one lock. It
// resets the draw schedule state, but it keeps any check-in reminder state for
// the same lock, because re-subscribing is not a new check-in cycle.
type Watch struct {
	DiscordUserID string
	LockID        string
	LastDraws     string
	NextCheckAt   time.Time
	// KeyholderSeenAt starts the keyholder change marker for a new watch. A
	// watch on the same lock keeps the marker it already has.
	KeyholderSeenAt time.Time
}

// Freeze records the freeze a watched lock is in. StartAt is the log
// timestamp of the freeze. PingAt is when the guaranteed notification is due,
// or zero when no ping is pending. Clearing both fields ends the freeze.
type Freeze struct {
	DiscordUserID string
	LockID        string
	StartAt       time.Time
	PingAt        time.Time
}

// Draws records a draw-schedule observation for a watched lock.
type Draws struct {
	DiscordUserID  string
	LockID         string
	LastDraws      string
	LastPicks      int
	LastNotifiedAt time.Time
	NextCheckAt    time.Time
}

// SeenDraw records a draw state the member has already seen in Locksmith. It
// updates the draw schedule like Draws and ends any tracked freeze, because a
// freeze the member has seen end must not still have a notice queued.
type SeenDraw struct {
	DiscordUserID string
	LockID        string
	LastDraws     string
	LastPicks     int
	NextCheckAt   time.Time
}

// Reminder records the check-in reminder stage for the current cycle.
type Reminder struct {
	DiscordUserID string
	LockID        string
	DueAt         time.Time
	Stage         string
	NextCheckAt   time.Time
}

// NotificationMessage is one DM the bot sent for a notification. The channel
// and message IDs are stored so the bot can delete old notifications later.
type NotificationMessage struct {
	MessageID     string
	DiscordUserID string
	ChannelID     string
	Kind          string
	CreatedAt     time.Time
	DeleteAt      time.Time
}

// LockObservation is one snapshot of an active lock's deck. CardCount is the
// current number of cards left, which ChastiSafe reports even for a hidden
// deck. DeckJSON is stored only for a visible deck. Draws is the lock's recent
// draw sequence, used to avoid recording the same state twice.
type LockObservation struct {
	LockID     string
	ObservedAt time.Time
	CardCount  int
	DeckTotal  int
	DeckJSON   string
	Draws      string
	Picks      int
	PicksOnly  bool
	Hidden     bool
}

// Document kinds stored in user_documents.
const (
	DocumentProfile = "profile"
	DocumentRules   = "rules"
	DocumentKinks   = "kinks"
)

func validDocumentKind(kind string) bool {
	switch kind {
	case DocumentProfile, DocumentRules, DocumentKinks:
		return true
	default:
		return false
	}
}

// UserDocument is one member's shared markdown document.
type UserDocument struct {
	DiscordUserID string
	Kind          string
	Handle        string
	Content       string
	UpdatedAt     time.Time
}

// Open opens the SQLite database, creating its directory if needed, and
// applies any pending migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("creating database directory: %w", err)
		}
	}

	dsn := fmt.Sprintf(
		"file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)",
		path,
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	db.SetMaxOpenConns(1)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}
	if err := migrate(pingCtx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating database: %w", err)
	}
	return &Store{db: db}, nil
}

// Close releases the database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= schemaVersion {
		return nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if version < 1 {
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS credentials (
				discord_user_id TEXT PRIMARY KEY,
				chastisafe_id   TEXT NOT NULL,
				chastisafe_user TEXT NOT NULL,
				secret          BLOB NOT NULL,
				created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
				updated_at      INTEGER NOT NULL DEFAULT (unixepoch())
			)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS notifications (
				discord_user_id  TEXT PRIMARY KEY,
				lock_id          TEXT NOT NULL DEFAULT '',
				last_draws       TEXT NOT NULL DEFAULT '',
				notified_ready   INTEGER NOT NULL DEFAULT 0,
				last_notified_at INTEGER NOT NULL DEFAULT 0,
				next_check_at    INTEGER NOT NULL DEFAULT 0,
				created_at       INTEGER NOT NULL DEFAULT (unixepoch())
			)`); err != nil {
			return err
		}
	}

	if version < 2 {
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE notifications ADD COLUMN last_picks INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}

	if version < 3 {
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS user_documents (
				discord_user_id TEXT NOT NULL,
				kind            TEXT NOT NULL,
				handle          TEXT NOT NULL DEFAULT '',
				content         TEXT NOT NULL,
				updated_at      INTEGER NOT NULL DEFAULT (unixepoch()),
				PRIMARY KEY (discord_user_id, kind)
			)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			CREATE INDEX IF NOT EXISTS idx_user_documents_handle
			ON user_documents(kind, handle)`); err != nil {
			return err
		}
	}

	if version < 4 {
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE notifications ADD COLUMN checkin_due_at INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE notifications ADD COLUMN checkin_stage TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}

	if version < 5 {
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS notification_messages (
				message_id      TEXT PRIMARY KEY,
				discord_user_id TEXT NOT NULL,
				channel_id      TEXT NOT NULL,
				kind            TEXT NOT NULL,
				created_at      INTEGER NOT NULL,
				delete_at       INTEGER NOT NULL
			)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			CREATE INDEX IF NOT EXISTS idx_notification_messages_delete_at
			ON notification_messages(delete_at)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			CREATE INDEX IF NOT EXISTS idx_notification_messages_user_kind
			ON notification_messages(discord_user_id, kind)`); err != nil {
			return err
		}
	}

	if version < 6 {
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE notifications ADD COLUMN freeze_start_at INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE notifications ADD COLUMN freeze_ping_at INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS notification_optouts (
				discord_user_id TEXT PRIMARY KEY,
				created_at      INTEGER NOT NULL DEFAULT (unixepoch())
			)`); err != nil {
			return err
		}
	}

	if version < 7 {
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS lock_observations (
				id          INTEGER PRIMARY KEY AUTOINCREMENT,
				lock_id     TEXT NOT NULL,
				observed_at INTEGER NOT NULL,
				cardcount   INTEGER NOT NULL,
				deck_total  INTEGER NOT NULL,
				deck_json   TEXT NOT NULL DEFAULT '',
				draws       TEXT NOT NULL DEFAULT '',
				hidden      INTEGER NOT NULL DEFAULT 0
			)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			CREATE INDEX IF NOT EXISTS idx_lock_observations_lock_time
			ON lock_observations(lock_id, observed_at)`); err != nil {
			return err
		}
	}

	if version < 8 {
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE lock_observations ADD COLUMN picks INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}

	if version < 9 {
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE lock_observations ADD COLUMN picks_only INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}

	if version < 10 {
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS user_preferences (
				discord_user_id TEXT PRIMARY KEY,
				timezone        TEXT NOT NULL DEFAULT '',
				created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
				updated_at      INTEGER NOT NULL DEFAULT (unixepoch())
			)`); err != nil {
			return err
		}
	}

	if version < 11 {
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE notifications ADD COLUMN keyholder_seen_at INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveCredential inserts or replaces a member's encrypted code.
func (s *Store) SaveCredential(ctx context.Context, cred *Credential) error {
	if cred == nil {
		return errors.New("store: credential is nil")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO credentials (
			discord_user_id, chastisafe_id, chastisafe_user, secret, updated_at
		) VALUES (?, ?, ?, ?, unixepoch())
		ON CONFLICT(discord_user_id) DO UPDATE SET
			chastisafe_id = excluded.chastisafe_id,
			chastisafe_user = excluded.chastisafe_user,
			secret = excluded.secret,
			updated_at = unixepoch()`,
		cred.DiscordUserID, cred.ChastiSafeID, cred.ChastiSafeUser, cred.Secret,
	)
	return err
}

// Credential returns a member's stored code, or (nil, nil) when they have not
// logged in.
func (s *Store) Credential(ctx context.Context, discordUserID string) (*Credential, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT discord_user_id, chastisafe_id, chastisafe_user, secret, created_at, updated_at
		FROM credentials WHERE discord_user_id = ?`, discordUserID)

	var (
		cred                 Credential
		createdAt, updatedAt int64
	)
	err := row.Scan(&cred.DiscordUserID, &cred.ChastiSafeID, &cred.ChastiSafeUser,
		&cred.Secret, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cred.CreatedAt = time.Unix(createdAt, 0).UTC()
	cred.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	return &cred, nil
}

// DeleteCredential removes a member's stored code and notification
// subscription. Tracked notification DMs stay until the notify loop expires
// them, so a rejected code can still clean up its messages once a session is
// available.
func (s *Store) DeleteCredential(ctx context.Context, discordUserID string) error {
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM credentials WHERE discord_user_id = ?`, discordUserID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM notifications WHERE discord_user_id = ?`, discordUserID)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM notification_optouts WHERE discord_user_id = ?`, discordUserID)
	return err
}

// Watch starts or refreshes a member's draw subscription. A new lock clears
// the check-in reminder state, because the stored reminder belongs to the old
// lock; the same lock keeps it, so re-subscribing cannot repeat a reminder.
func (s *Store) Watch(ctx context.Context, w Watch) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO notifications (
			discord_user_id, lock_id, last_draws, last_picks, last_notified_at,
			next_check_at, checkin_due_at, checkin_stage, keyholder_seen_at
		) VALUES (?, ?, ?, 0, 0, ?, 0, '', ?)
		ON CONFLICT(discord_user_id) DO UPDATE SET
			lock_id = excluded.lock_id,
			last_draws = excluded.last_draws,
			last_picks = excluded.last_picks,
			last_notified_at = excluded.last_notified_at,
			next_check_at = excluded.next_check_at,
			checkin_due_at = CASE
				WHEN notifications.lock_id = excluded.lock_id
				THEN notifications.checkin_due_at ELSE 0 END,
			checkin_stage = CASE
				WHEN notifications.lock_id = excluded.lock_id
				THEN notifications.checkin_stage ELSE '' END,
			freeze_start_at = CASE
				WHEN notifications.lock_id = excluded.lock_id
				THEN notifications.freeze_start_at ELSE 0 END,
			freeze_ping_at = CASE
				WHEN notifications.lock_id = excluded.lock_id
				THEN notifications.freeze_ping_at ELSE 0 END,
			keyholder_seen_at = CASE
				WHEN notifications.lock_id = excluded.lock_id
				THEN notifications.keyholder_seen_at ELSE excluded.keyholder_seen_at END`,
		w.DiscordUserID, w.LockID, w.LastDraws, w.NextCheckAt.Unix(),
		unixSeconds(w.KeyholderSeenAt),
	)
	return err
}

// RecordDraws stores a draw-schedule observation. It leaves the check-in
// reminder state untouched.
func (s *Store) RecordDraws(ctx context.Context, d Draws) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications
		SET lock_id = ?, last_draws = ?, last_picks = ?, last_notified_at = ?,
			next_check_at = ?
		WHERE discord_user_id = ?`,
		d.LockID, d.LastDraws, d.LastPicks, d.LastNotifiedAt.Unix(),
		d.NextCheckAt.Unix(), d.DiscordUserID,
	)
	return err
}

// RecordSeenDraw stores a draw state the member has already seen. It ends any
// tracked freeze, so a notice queued for it cannot arrive after the member has
// seen the lock unfrozen. A watch on another lock keeps its state.
func (s *Store) RecordSeenDraw(ctx context.Context, d SeenDraw) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications
		SET last_draws = ?, last_picks = ?, next_check_at = ?,
			freeze_start_at = 0, freeze_ping_at = 0
		WHERE discord_user_id = ? AND lock_id = ?`,
		d.LastDraws, d.LastPicks, d.NextCheckAt.Unix(),
		d.DiscordUserID, d.LockID,
	)
	return err
}

// RecordFreeze stores the freeze a watched lock is in. It leaves the draw
// schedule and check-in reminder state untouched.
func (s *Store) RecordFreeze(ctx context.Context, fr Freeze) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications
		SET lock_id = ?, freeze_start_at = ?, freeze_ping_at = ?
		WHERE discord_user_id = ?`,
		fr.LockID, unixSeconds(fr.StartAt), unixSeconds(fr.PingAt), fr.DiscordUserID,
	)
	return err
}

// ClearFreeze ends the tracked freeze for one lock, so the next draw is
// announced normally. A lock switch leaves the new lock's state alone.
func (s *Store) ClearFreeze(ctx context.Context, discordUserID, lockID string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications
		SET freeze_start_at = 0, freeze_ping_at = 0
		WHERE discord_user_id = ? AND lock_id = ?`, discordUserID, lockID)
	return err
}

// RecordKeyholderSeen stores the log moment up to which keyholder changes have
// been handled. It only touches the named lock, so a stale poll cannot move the
// marker on a lock the member has just started watching.
func (s *Store) RecordKeyholderSeen(ctx context.Context, discordUserID, lockID string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications
		SET keyholder_seen_at = ?
		WHERE discord_user_id = ? AND lock_id = ?`,
		unixSeconds(at), discordUserID, lockID)
	return err
}

// RecordReminder stores the check-in reminder stage. It leaves the draw
// schedule state untouched.
func (s *Store) RecordReminder(ctx context.Context, r Reminder) error {
	due := int64(0)
	if !r.DueAt.IsZero() {
		due = r.DueAt.Unix()
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications
		SET lock_id = ?, checkin_due_at = ?, checkin_stage = ?, next_check_at = ?
		WHERE discord_user_id = ?`,
		r.LockID, due, r.Stage, r.NextCheckAt.Unix(), r.DiscordUserID,
	)
	return err
}

// Reschedule moves the next poll without touching draw or reminder state.
func (s *Store) Reschedule(ctx context.Context, discordUserID string, nextCheckAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications SET next_check_at = ? WHERE discord_user_id = ?`,
		nextCheckAt.Unix(), discordUserID,
	)
	return err
}

// Unsubscribe removes a member's draw notifications. Deleting a missing row is
// not an error.
func (s *Store) Unsubscribe(ctx context.Context, discordUserID string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM notifications WHERE discord_user_id = ?`, discordUserID)
	return err
}

// OptOut records that a member turned notifications off on purpose, so the
// startup backfill does not turn them back on.
func (s *Store) OptOut(ctx context.Context, discordUserID string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO notification_optouts (discord_user_id) VALUES (?)
		ON CONFLICT(discord_user_id) DO NOTHING`, discordUserID)
	return err
}

// OptIn clears a recorded opt-out. Watching a lock is an explicit request for
// reminders, so it always opts the member back in.
func (s *Store) OptIn(ctx context.Context, discordUserID string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM notification_optouts WHERE discord_user_id = ?`, discordUserID)
	return err
}

// UnwatchedCredentialIDs returns members who have a stored code but no
// subscription and no recorded opt-out. They are the candidates for the
// startup backfill that restores subscriptions which ended for a reason other
// than the member turning them off.
func (s *Store) UnwatchedCredentialIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.discord_user_id
		FROM credentials c
		LEFT JOIN notifications n ON n.discord_user_id = c.discord_user_id
		WHERE n.discord_user_id IS NULL
			AND NOT EXISTS (
				SELECT 1 FROM notification_optouts o
				WHERE o.discord_user_id = c.discord_user_id
			)
		ORDER BY c.discord_user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		out = append(out, userID)
	}
	return out, rows.Err()
}

// RecordNotificationMessage remembers a sent notification DM so it can be
// deleted later.
func (s *Store) RecordNotificationMessage(ctx context.Context, m NotificationMessage) error {
	if m.MessageID == "" {
		return errors.New("store: notification message ID is empty")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO notification_messages (
			message_id, discord_user_id, channel_id, kind, created_at, delete_at
		) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(message_id) DO UPDATE SET
			discord_user_id = excluded.discord_user_id,
			channel_id = excluded.channel_id,
			kind = excluded.kind,
			created_at = excluded.created_at,
			delete_at = excluded.delete_at`,
		m.MessageID, m.DiscordUserID, m.ChannelID, m.Kind, m.CreatedAt.Unix(), m.DeleteAt.Unix(),
	)
	return err
}

// NotificationMessages returns a member's tracked notification DMs.
func (s *Store) NotificationMessages(ctx context.Context, discordUserID string) ([]NotificationMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT message_id, discord_user_id, channel_id, kind, created_at, delete_at
		FROM notification_messages
		WHERE discord_user_id = ?
		ORDER BY created_at`, discordUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []NotificationMessage
	for rows.Next() {
		m, err := scanNotificationMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DueNotificationMessages returns notification DMs whose delete time has
// passed.
func (s *Store) DueNotificationMessages(ctx context.Context, now time.Time) ([]NotificationMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT message_id, discord_user_id, channel_id, kind, created_at, delete_at
		FROM notification_messages
		WHERE delete_at <= ?
		ORDER BY delete_at`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []NotificationMessage
	for rows.Next() {
		m, err := scanNotificationMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ForgetNotificationMessage removes a tracked notification DM.
func (s *Store) ForgetNotificationMessage(ctx context.Context, messageID string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM notification_messages WHERE message_id = ?`, messageID)
	return err
}

// ClearCheckin resets the check-in reminder state for one watched lock, so the
// next cycle can notify again.
func (s *Store) ClearCheckin(ctx context.Context, discordUserID, lockID string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications
		SET checkin_due_at = 0, checkin_stage = ''
		WHERE discord_user_id = ? AND lock_id = ?`, discordUserID, lockID)
	return err
}

// Notification returns a member's subscription, or (nil, nil).
func (s *Store) Notification(ctx context.Context, discordUserID string) (*Notification, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT discord_user_id, lock_id, last_draws, last_picks, last_notified_at,
			next_check_at, created_at, checkin_due_at, checkin_stage,
			freeze_start_at, freeze_ping_at, keyholder_seen_at
		FROM notifications WHERE discord_user_id = ?`, discordUserID)
	return scanNotification(row)
}

// DueNotifications returns every subscription whose next check is due.
func (s *Store) DueNotifications(ctx context.Context, now time.Time) ([]Notification, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT discord_user_id, lock_id, last_draws, last_picks, last_notified_at,
			next_check_at, created_at, checkin_due_at, checkin_stage,
			freeze_start_at, freeze_ping_at, keyholder_seen_at
		FROM notifications
		WHERE next_check_at <= ?
		ORDER BY next_check_at`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Notification
	for rows.Next() {
		row := rows
		n, err := scanNotification(row)
		if err != nil {
			return nil, err
		}
		if n != nil {
			out = append(out, *n)
		}
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanNotification(row scanner) (*Notification, error) {
	var (
		n                                Notification
		lastNotified, nextCheck, created int64
		checkinDue                       int64
		freezeStart, freezePing          int64
		keyholderSeen                    int64
	)
	err := row.Scan(&n.DiscordUserID, &n.LockID, &n.LastDraws, &n.LastPicks,
		&lastNotified, &nextCheck, &created, &checkinDue, &n.CheckinStage,
		&freezeStart, &freezePing, &keyholderSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n.LastNotifiedAt = time.Unix(lastNotified, 0).UTC()
	n.NextCheckAt = time.Unix(nextCheck, 0).UTC()
	n.CreatedAt = time.Unix(created, 0).UTC()
	n.CheckinDueAt = time.Time{}
	if checkinDue != 0 {
		n.CheckinDueAt = time.Unix(checkinDue, 0).UTC()
	}
	n.FreezeStartAt = time.Time{}
	if freezeStart != 0 {
		n.FreezeStartAt = time.Unix(freezeStart, 0).UTC()
	}
	n.FreezePingAt = time.Time{}
	if freezePing != 0 {
		n.FreezePingAt = time.Unix(freezePing, 0).UTC()
	}
	n.KeyholderSeenAt = time.Time{}
	if keyholderSeen != 0 {
		n.KeyholderSeenAt = time.Unix(keyholderSeen, 0).UTC()
	}
	return &n, nil
}

func unixMillis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// unixSeconds converts a stored moment to unix seconds, with zero meaning the
// moment is not set.
func unixSeconds(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func scanNotificationMessage(row scanner) (NotificationMessage, error) {
	var (
		m                   NotificationMessage
		createdAt, deleteAt int64
	)
	err := row.Scan(&m.MessageID, &m.DiscordUserID, &m.ChannelID, &m.Kind, &createdAt, &deleteAt)
	if err != nil {
		return NotificationMessage{}, err
	}
	m.CreatedAt = time.Unix(createdAt, 0).UTC()
	m.DeleteAt = time.Unix(deleteAt, 0).UTC()
	return m, nil
}

// RecordLockObservation stores a deck snapshot when it differs from the latest
// one. A repeated poll of an unchanged lock does not create a row.
func (s *Store) RecordLockObservation(ctx context.Context, obs LockObservation) error {
	if obs.LockID == "" {
		return errors.New("store: lock observation has no lock ID")
	}
	latest, err := s.LatestLockObservation(ctx, obs.LockID)
	if err != nil {
		return err
	}
	if latest != nil &&
		latest.CardCount == obs.CardCount &&
		latest.DeckTotal == obs.DeckTotal &&
		latest.DeckJSON == obs.DeckJSON &&
		latest.Draws == obs.Draws &&
		latest.Picks == obs.Picks &&
		latest.PicksOnly == obs.PicksOnly &&
		latest.Hidden == obs.Hidden {
		return nil
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO lock_observations (
			lock_id, observed_at, cardcount, deck_total, deck_json, draws, picks, picks_only, hidden
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		obs.LockID, unixMillis(obs.ObservedAt), obs.CardCount, obs.DeckTotal,
		obs.DeckJSON, obs.Draws, obs.Picks, boolInt(obs.PicksOnly), boolInt(obs.Hidden),
	)
	return err
}

// LockObservations returns a lock's observations since a moment, oldest first.
func (s *Store) LockObservations(ctx context.Context, lockID string, since time.Time) ([]LockObservation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT lock_id, observed_at, cardcount, deck_total, deck_json, draws, picks, picks_only, hidden
		FROM lock_observations
		WHERE lock_id = ? AND observed_at >= ?
		ORDER BY observed_at`,
		lockID, unixMillis(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LockObservation
	for rows.Next() {
		var (
			obs       LockObservation
			observed  int64
			picksOnly int
			hidden    int
		)
		if err := rows.Scan(&obs.LockID, &observed, &obs.CardCount, &obs.DeckTotal,
			&obs.DeckJSON, &obs.Draws, &obs.Picks, &picksOnly, &hidden); err != nil {
			return nil, err
		}
		obs.ObservedAt = time.UnixMilli(observed).UTC()
		obs.PicksOnly = picksOnly != 0
		obs.Hidden = hidden != 0
		out = append(out, obs)
	}
	return out, rows.Err()
}

// LatestLockObservation returns a lock's newest observation, or (nil, nil).
func (s *Store) LatestLockObservation(ctx context.Context, lockID string) (*LockObservation, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT lock_id, observed_at, cardcount, deck_total, deck_json, draws, picks, picks_only, hidden
		FROM lock_observations
		WHERE lock_id = ?
		ORDER BY observed_at DESC
		LIMIT 1`, lockID)

	var (
		obs       LockObservation
		observed  int64
		picksOnly int
		hidden    int
	)
	err := row.Scan(&obs.LockID, &observed, &obs.CardCount, &obs.DeckTotal,
		&obs.DeckJSON, &obs.Draws, &obs.Picks, &picksOnly, &hidden)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	obs.ObservedAt = time.UnixMilli(observed).UTC()
	obs.PicksOnly = picksOnly != 0
	obs.Hidden = hidden != 0
	return &obs, nil
}

// PruneLockObservations removes snapshots older than a moment.
func (s *Store) PruneLockObservations(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM lock_observations WHERE observed_at < ?`, unixMillis(before))
	return err
}

// SaveDocument inserts or replaces a member's markdown document.
func (s *Store) SaveDocument(ctx context.Context, doc *UserDocument) error {
	if doc == nil {
		return errors.New("store: document is nil")
	}
	if !validDocumentKind(doc.Kind) {
		return fmt.Errorf("store: unknown document kind %q", doc.Kind)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_documents (discord_user_id, kind, handle, content, updated_at)
		VALUES (?, ?, ?, ?, unixepoch())
		ON CONFLICT(discord_user_id, kind) DO UPDATE SET
			handle = excluded.handle,
			content = excluded.content,
			updated_at = unixepoch()`,
		doc.DiscordUserID, doc.Kind, doc.Handle, doc.Content,
	)
	return err
}

// Document returns a member's document, or (nil, nil) when it is not set.
func (s *Store) Document(ctx context.Context, userID, kind string) (*UserDocument, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT discord_user_id, kind, handle, content, updated_at
		FROM user_documents
		WHERE discord_user_id = ? AND kind = ?`, userID, kind)

	var (
		doc     UserDocument
		updated int64
	)
	err := row.Scan(&doc.DiscordUserID, &doc.Kind, &doc.Handle, &doc.Content, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	doc.UpdatedAt = time.Unix(updated, 0).UTC()
	return &doc, nil
}

// DeleteDocument removes a member's document. Deleting a missing row is not an
// error.
func (s *Store) DeleteDocument(ctx context.Context, userID, kind string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM user_documents WHERE discord_user_id = ? AND kind = ?`, userID, kind)
	return err
}

// UpdateHandle refreshes the stored Discord handle for a member's documents.
func (s *Store) UpdateHandle(ctx context.Context, userID, handle string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE user_documents SET handle = ? WHERE discord_user_id = ?`, handle, userID)
	return err
}

// UserByChastiSafeName resolves a ChastiSafe username without its
// discriminator to a Discord user ID.
func (s *Store) UserByChastiSafeName(ctx context.Context, name string) (string, bool, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT discord_user_id FROM credentials
		WHERE lower(chastisafe_user) = lower(?)
		   OR lower(chastisafe_user) LIKE lower(?) || '#%'
		LIMIT 1`, name, name)

	var id string
	err := row.Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

// UserByHandle resolves a stored Discord handle to a Discord user ID.
func (s *Store) UserByHandle(ctx context.Context, handle string) (string, bool, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT discord_user_id FROM user_documents
		WHERE handle = ? AND kind IN (?, ?, ?)
		LIMIT 1`, handle, DocumentProfile, DocumentRules, DocumentKinks)

	var id string
	err := row.Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

// Timezone returns the IANA zone a member chose for report day boundaries, or
// "" when none is set. An empty zone means UTC.
func (s *Store) Timezone(ctx context.Context, discordUserID string) (string, error) {
	if s == nil || s.db == nil {
		return "", nil
	}
	var zone string
	err := s.db.QueryRowContext(ctx,
		`SELECT timezone FROM user_preferences WHERE discord_user_id = ?`,
		discordUserID).Scan(&zone)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return zone, nil
}

// SetTimezone stores a member's IANA zone. An empty zone clears the choice.
func (s *Store) SetTimezone(ctx context.Context, discordUserID, zone string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_preferences (discord_user_id, timezone, updated_at)
		VALUES (?, ?, unixepoch())
		ON CONFLICT(discord_user_id) DO UPDATE SET
			timezone = excluded.timezone,
			updated_at = unixepoch()`,
		discordUserID, zone,
	)
	return err
}
