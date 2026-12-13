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

var (
	ErrTopicExists   = errors.New("topic already exists")
	ErrTopicNotFound = errors.New("topic not found")
	ErrNoSubskill    = errors.New("subskill not found")
)

type Store struct{ db *sql.DB }

type Topic struct {
	ID        int64
	Name      string
	Project   string
	CreatedAt time.Time
	Subskills []Subskill
}

type Subskill struct {
	ID         int64
	Name       string
	Stability  float64
	Difficulty float64
	Due        time.Time
	LastReview time.Time
	Evidence   []Evidence
	Notes      []Note
}

type Evidence struct {
	Level  int
	Passed bool
	Recall bool
	Quote  string
	At     time.Time
}

type Note struct {
	Text string
	At   time.Time
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS topics (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	project TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS subskills (
	id INTEGER PRIMARY KEY,
	topic_id INTEGER NOT NULL REFERENCES topics(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	position INTEGER NOT NULL,
	stability REAL NOT NULL DEFAULT 0,
	difficulty REAL NOT NULL DEFAULT 0,
	due TEXT NOT NULL DEFAULT '',
	last_review TEXT NOT NULL DEFAULT '',
	UNIQUE (topic_id, name)
);
CREATE TABLE IF NOT EXISTS evidence (
	id INTEGER PRIMARY KEY,
	subskill_id INTEGER NOT NULL REFERENCES subskills(id) ON DELETE CASCADE,
	level INTEGER NOT NULL,
	passed INTEGER NOT NULL,
	recall INTEGER NOT NULL,
	quote TEXT NOT NULL,
	at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS notes (
	id INTEGER PRIMARY KEY,
	subskill_id INTEGER NOT NULL REFERENCES subskills(id) ON DELETE CASCADE,
	text TEXT NOT NULL,
	at TEXT NOT NULL
);`)
	return err
}

func (s *Store) CreateTopic(ctx context.Context, name, project string, subskills []string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM topics WHERE name = ?`, name).Scan(&exists); err != nil {
		return err
	}
	if exists > 0 {
		return fmt.Errorf("%w: %s", ErrTopicExists, name)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO topics (name, project, created_at) VALUES (?, ?, ?)`, name, project, stamp(now))
	if err != nil {
		return err
	}
	topicID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for i, sub := range subskills {
		if _, err := tx.ExecContext(ctx, `INSERT INTO subskills (topic_id, name, position) VALUES (?, ?, ?)`, topicID, sub, i); err != nil {
			return fmt.Errorf("subskill %q: %w", sub, err)
		}
	}
	return tx.Commit()
}

func (s *Store) Topics(ctx context.Context) ([]Topic, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, project, created_at FROM topics ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var topics []Topic
	for rows.Next() {
		var t Topic
		var created string
		if err := rows.Scan(&t.ID, &t.Name, &t.Project, &created); err != nil {
			return nil, err
		}
		t.CreatedAt = parse(created)
		topics = append(topics, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range topics {
		if topics[i].Subskills, err = s.subskills(ctx, topics[i].ID); err != nil {
			return nil, err
		}
	}
	return topics, nil
}

func (s *Store) Topic(ctx context.Context, name string) (Topic, error) {
	topics, err := s.Topics(ctx)
	if err != nil {
		return Topic{}, err
	}
	for _, t := range topics {
		if t.Name == name {
			return t, nil
		}
	}
	return Topic{}, fmt.Errorf("%w: %s", ErrTopicNotFound, name)
}

func (s *Store) subskills(ctx context.Context, topicID int64) ([]Subskill, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, stability, difficulty, due, last_review FROM subskills
WHERE topic_id = ? ORDER BY position`, topicID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var subs []Subskill
	for rows.Next() {
		var sub Subskill
		var due, last string
		if err := rows.Scan(&sub.ID, &sub.Name, &sub.Stability, &sub.Difficulty, &due, &last); err != nil {
			return nil, err
		}
		sub.Due, sub.LastReview = parse(due), parse(last)
		subs = append(subs, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range subs {
		if subs[i].Evidence, err = s.evidence(ctx, subs[i].ID); err != nil {
			return nil, err
		}
		if subs[i].Notes, err = s.notes(ctx, subs[i].ID); err != nil {
			return nil, err
		}
	}
	return subs, nil
}

func (s *Store) evidence(ctx context.Context, subskillID int64) ([]Evidence, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT level, passed, recall, quote, at FROM evidence WHERE subskill_id = ? ORDER BY at, id`, subskillID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Evidence
	for rows.Next() {
		var e Evidence
		var at string
		if err := rows.Scan(&e.Level, &e.Passed, &e.Recall, &e.Quote, &at); err != nil {
			return nil, err
		}
		e.At = parse(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) notes(ctx context.Context, subskillID int64) ([]Note, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT text, at FROM notes WHERE subskill_id = ? ORDER BY at, id`, subskillID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Note
	for rows.Next() {
		var n Note
		var at string
		if err := rows.Scan(&n.Text, &at); err != nil {
			return nil, err
		}
		n.At = parse(at)
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) AddEvidence(ctx context.Context, subskillID int64, e Evidence) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO evidence (subskill_id, level, passed, recall, quote, at) VALUES (?, ?, ?, ?, ?, ?)`,
		subskillID, e.Level, e.Passed, e.Recall, e.Quote, stamp(e.At))
	return err
}

func (s *Store) Schedule(ctx context.Context, subskillID int64, stability, difficulty float64, due, lastReview time.Time) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE subskills SET stability = ?, difficulty = ?, due = ?, last_review = ? WHERE id = ?`,
		stability, difficulty, stamp(due), stamp(lastReview), subskillID)
	return err
}

func (s *Store) AddNote(ctx context.Context, subskillID int64, text string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO notes (subskill_id, text, at) VALUES (?, ?, ?)`, subskillID, text, stamp(now))
	return err
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parse(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
