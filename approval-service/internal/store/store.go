package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// RequestStatus represents the lifecycle state of an access request.
type RequestStatus string

const (
	StatusPending  RequestStatus = "pending"
	StatusApproved RequestStatus = "approved"
	StatusRejected RequestStatus = "rejected"
	StatusExpired  RequestStatus = "expired"
)

// Request is the core data model stored per access request.
type Request struct {
	ID                   string
	UserName             string
	UserEmail            string
	UserDisplayName      string
	ADGroupName          string
	ManagerEmail         string
	BusinessJustification string
	Urgency              string
	PipelineExecutionURL string

	ApproveToken string
	RejectToken  string
	ApproveExp   time.Time
	RejectExp    time.Time

	Status    RequestStatus
	DecidedBy string
	DecidedAt *time.Time

	CreatedAt time.Time
}

// Store is the persistence layer for approval requests.
type Store interface {
	Save(r *Request) error
	GetByID(id string) (*Request, error)
	GetByApproveToken(token string) (*Request, error)
	GetByRejectToken(token string) (*Request, error)
	MarkApproved(id, decidedBy string) error
	MarkRejected(id, decidedBy string) error
}

type sqliteStore struct {
	db *sql.DB
}

// NewSQLiteStore opens (or creates) the SQLite database at the given path and
// runs the schema migration.
func NewSQLiteStore(path string) (Store, error) {
	db, err := sql.Open("sqlite3", path+"?_journal=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := migrate(db); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &sqliteStore{db: db}, nil
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS requests (
		id                     TEXT PRIMARY KEY,
		user_name              TEXT NOT NULL,
		user_email             TEXT NOT NULL,
		user_display_name      TEXT NOT NULL,
		ad_group_name          TEXT NOT NULL,
		manager_email          TEXT NOT NULL,
		business_justification TEXT NOT NULL,
		urgency                TEXT NOT NULL,
		pipeline_execution_url TEXT NOT NULL,
		approve_token          TEXT NOT NULL UNIQUE,
		reject_token           TEXT NOT NULL UNIQUE,
		approve_exp            DATETIME NOT NULL,
		reject_exp             DATETIME NOT NULL,
		status                 TEXT NOT NULL DEFAULT 'pending',
		decided_by             TEXT,
		decided_at             DATETIME,
		created_at             DATETIME NOT NULL
	)`)
	return err
}

func (s *sqliteStore) Save(r *Request) error {
	_, err := s.db.Exec(`
	INSERT INTO requests (
		id, user_name, user_email, user_display_name, ad_group_name,
		manager_email, business_justification, urgency, pipeline_execution_url,
		approve_token, reject_token, approve_exp, reject_exp,
		status, created_at
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.UserName, r.UserEmail, r.UserDisplayName, r.ADGroupName,
		r.ManagerEmail, r.BusinessJustification, r.Urgency, r.PipelineExecutionURL,
		r.ApproveToken, r.RejectToken,
		r.ApproveExp.UTC(), r.RejectExp.UTC(),
		string(StatusPending), r.CreatedAt.UTC(),
	)
	return err
}

func (s *sqliteStore) GetByID(id string) (*Request, error) {
	return s.scanRow(s.db.QueryRow(`SELECT * FROM requests WHERE id = ?`, id))
}

func (s *sqliteStore) GetByApproveToken(token string) (*Request, error) {
	return s.scanRow(s.db.QueryRow(`SELECT * FROM requests WHERE approve_token = ?`, token))
}

func (s *sqliteStore) GetByRejectToken(token string) (*Request, error) {
	return s.scanRow(s.db.QueryRow(`SELECT * FROM requests WHERE reject_token = ?`, token))
}

func (s *sqliteStore) MarkApproved(id, decidedBy string) error {
	now := time.Now().UTC()
	res, err := s.db.Exec(`
	UPDATE requests SET status = 'approved', decided_by = ?, decided_at = ?
	WHERE id = ? AND status = 'pending'`, decidedBy, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("request %s not found or already decided", id)
	}
	return nil
}

func (s *sqliteStore) MarkRejected(id, decidedBy string) error {
	now := time.Now().UTC()
	res, err := s.db.Exec(`
	UPDATE requests SET status = 'rejected', decided_by = ?, decided_at = ?
	WHERE id = ? AND status = 'pending'`, decidedBy, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("request %s not found or already decided", id)
	}
	return nil
}

func (s *sqliteStore) scanRow(row *sql.Row) (*Request, error) {
	var r Request
	var decidedBy sql.NullString
	var decidedAt sql.NullTime
	var approveExp, rejectExp string

	err := row.Scan(
		&r.ID, &r.UserName, &r.UserEmail, &r.UserDisplayName, &r.ADGroupName,
		&r.ManagerEmail, &r.BusinessJustification, &r.Urgency, &r.PipelineExecutionURL,
		&r.ApproveToken, &r.RejectToken,
		&approveExp, &rejectExp,
		&r.Status, &decidedBy, &decidedAt, &r.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	r.DecidedBy = decidedBy.String
	if decidedAt.Valid {
		t := decidedAt.Time
		r.DecidedAt = &t
	}

	r.ApproveExp, _ = time.Parse(time.RFC3339, approveExp)
	r.RejectExp, _ = time.Parse(time.RFC3339, rejectExp)
	return &r, nil
}
