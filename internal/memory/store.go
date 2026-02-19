package memory

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Event represents a single command execution event
type Event struct {
	ID        int64
	Host      string
	Command   string
	Output    string
	ExitCode  int
	Status    string // ok | changed | failed
	UserInput string // original natural language input from user
	Duration  int64  // milliseconds
	Timestamp time.Time
}

// Intent represents a learned user intent
type Intent struct {
	ID        int64
	Phrase    string
	Command   string
	HostOS    string
	Frequency int
	LastUsed  time.Time
}

// Store is the SQLite-backed event store
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at the given path
func Open(dbPath string) (*Store, error) {
	if dbPath == "" {
		home, _ := os.UserHomeDir()
		dbPath = filepath.Join(home, ".rae", "rae.db")
	}

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("creating db directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating database: %w", err)
	}

	return store, nil
}

func (s *Store) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS events (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		host       TEXT NOT NULL,
		command    TEXT NOT NULL,
		output     TEXT,
		exit_code  INTEGER DEFAULT 0,
		status     TEXT DEFAULT 'ok',
		user_input TEXT,
		duration   INTEGER DEFAULT 0,
		timestamp  DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_events_host ON events(host);
	CREATE INDEX IF NOT EXISTS idx_events_timestamp ON events(timestamp);
	CREATE INDEX IF NOT EXISTS idx_events_status ON events(status);

	CREATE TABLE IF NOT EXISTS intents (
		id        INTEGER PRIMARY KEY AUTOINCREMENT,
		phrase    TEXT NOT NULL,
		command   TEXT NOT NULL,
		host_os   TEXT,
		frequency INTEGER DEFAULT 1,
		last_used DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE UNIQUE INDEX IF NOT EXISTS idx_intents_phrase_os ON intents(phrase, host_os);
	`
	_, err := s.db.Exec(schema)
	return err
}

// SaveEvent persists an event to the store
func (s *Store) SaveEvent(e *Event) (int64, error) {
	res, err := s.db.Exec(`
		INSERT INTO events (host, command, output, exit_code, status, user_input, duration, timestamp)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Host, e.Command, e.Output, e.ExitCode, e.Status, e.UserInput, e.Duration, e.Timestamp,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GetEvents returns events for a host, ordered by timestamp desc
func (s *Store) GetEvents(host string, limit int) ([]*Event, error) {
	query := `SELECT id, host, command, output, exit_code, status, user_input, duration, timestamp
	          FROM events WHERE host = ? ORDER BY timestamp DESC LIMIT ?`
	if host == "" {
		query = `SELECT id, host, command, output, exit_code, status, user_input, duration, timestamp
		          FROM events ORDER BY timestamp DESC LIMIT ?`
		rows, err := s.db.Query(query, limit)
		if err != nil {
			return nil, err
		}
		return scanEvents(rows)
	}
	rows, err := s.db.Query(query, host, limit)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// GetEventsSince returns events after a given time
func (s *Store) GetEventsSince(host string, since time.Time, limit int) ([]*Event, error) {
	query := `SELECT id, host, command, output, exit_code, status, user_input, duration, timestamp
	          FROM events WHERE host = ? AND timestamp >= ? ORDER BY timestamp DESC LIMIT ?`
	rows, err := s.db.Query(query, host, since, limit)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// SearchEvents searches events by keyword in command or output
func (s *Store) SearchEvents(keyword, host string, limit int) ([]*Event, error) {
	like := "%" + keyword + "%"
	var rows *sql.Rows
	var err error
	if host != "" {
		rows, err = s.db.Query(`
			SELECT id, host, command, output, exit_code, status, user_input, duration, timestamp
			FROM events WHERE host = ? AND (command LIKE ? OR output LIKE ? OR user_input LIKE ?)
			ORDER BY timestamp DESC LIMIT ?`, host, like, like, like, limit)
	} else {
		rows, err = s.db.Query(`
			SELECT id, host, command, output, exit_code, status, user_input, duration, timestamp
			FROM events WHERE command LIKE ? OR output LIKE ? OR user_input LIKE ?
			ORDER BY timestamp DESC LIMIT ?`, like, like, like, limit)
	}
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// GetAllCommands returns all unique commands for a host (for ML training)
func (s *Store) GetAllCommands(host string) ([]string, error) {
	var rows *sql.Rows
	var err error
	if host != "" {
		rows, err = s.db.Query(`SELECT DISTINCT command FROM events WHERE host = ? ORDER BY timestamp DESC`, host)
	} else {
		rows, err = s.db.Query(`SELECT DISTINCT command FROM events ORDER BY timestamp DESC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cmds []string
	for rows.Next() {
		var cmd string
		if err := rows.Scan(&cmd); err != nil {
			continue
		}
		cmds = append(cmds, cmd)
	}
	return cmds, nil
}

// GetCommandFrequency returns command frequency per host
func (s *Store) GetCommandFrequency(host string, topN int) ([]CommandFreq, error) {
	var rows *sql.Rows
	var err error
	if host != "" {
		rows, err = s.db.Query(`
			SELECT command, COUNT(*) as freq FROM events WHERE host = ?
			GROUP BY command ORDER BY freq DESC LIMIT ?`, host, topN)
	} else {
		rows, err = s.db.Query(`
			SELECT command, COUNT(*) as freq FROM events
			GROUP BY command ORDER BY freq DESC LIMIT ?`, topN)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []CommandFreq
	for rows.Next() {
		var cf CommandFreq
		if err := rows.Scan(&cf.Command, &cf.Frequency); err != nil {
			continue
		}
		result = append(result, cf)
	}
	return result, nil
}

// CommandFreq holds a command and its execution frequency
type CommandFreq struct {
	Command   string
	Frequency int
}

// UpsertIntent saves or updates a learned intent
func (s *Store) UpsertIntent(phrase, command, hostOS string) error {
	_, err := s.db.Exec(`
		INSERT INTO intents (phrase, command, host_os, frequency, last_used)
		VALUES (?, ?, ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT(phrase, host_os) DO UPDATE SET
			command = excluded.command,
			frequency = frequency + 1,
			last_used = CURRENT_TIMESTAMP`,
		phrase, command, hostOS)
	return err
}

// GetIntents returns all learned intents
func (s *Store) GetIntents() ([]*Intent, error) {
	rows, err := s.db.Query(`
		SELECT id, phrase, command, host_os, frequency, last_used FROM intents
		ORDER BY frequency DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var intents []*Intent
	for rows.Next() {
		i := &Intent{}
		if err := rows.Scan(&i.ID, &i.Phrase, &i.Command, &i.HostOS, &i.Frequency, &i.LastUsed); err != nil {
			continue
		}
		intents = append(intents, i)
	}
	return intents, nil
}

// GetFailedEvents returns recent failed events for anomaly detection
func (s *Store) GetFailedEvents(host string, limit int) ([]*Event, error) {
	rows, err := s.db.Query(`
		SELECT id, host, command, output, exit_code, status, user_input, duration, timestamp
		FROM events WHERE host = ? AND status = 'failed'
		ORDER BY timestamp DESC LIMIT ?`, host, limit)
	if err != nil {
		return nil, err
	}
	return scanEvents(rows)
}

// GetStats returns basic stats for a host
func (s *Store) GetStats(host string) (*HostStats, error) {
	stats := &HostStats{Host: host}
	err := s.db.QueryRow(`
		SELECT
			COUNT(*) as total,
			SUM(CASE WHEN status='ok' THEN 1 ELSE 0 END) as ok_count,
			SUM(CASE WHEN status='failed' THEN 1 ELSE 0 END) as failed_count,
			AVG(duration) as avg_duration
		FROM events WHERE host = ?`, host).Scan(
		&stats.Total, &stats.OKCount, &stats.FailedCount, &stats.AvgDuration)
	return stats, err
}

// HostStats holds aggregate statistics for a host
type HostStats struct {
	Host        string
	Total       int
	OKCount     int
	FailedCount int
	AvgDuration float64
}

// Close closes the database
func (s *Store) Close() error {
	return s.db.Close()
}

func scanEvents(rows *sql.Rows) ([]*Event, error) {
	defer rows.Close()
	var events []*Event
	for rows.Next() {
		e := &Event{}
		if err := rows.Scan(&e.ID, &e.Host, &e.Command, &e.Output, &e.ExitCode,
			&e.Status, &e.UserInput, &e.Duration, &e.Timestamp); err != nil {
			continue
		}
		events = append(events, e)
	}
	return events, rows.Err()
}
