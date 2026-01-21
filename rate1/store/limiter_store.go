package store

import (
	"database/sql"
	"rate-limiter1/models"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type LimiterStore struct {
	db *sql.DB
}

func NewLimiterStore(dbPath string) (*LimiterStore, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}

	schema := `
	CREATE TABLE IF NOT EXISTS rate_limits(
		client_id TEXT PRIMARY KEY,
		tokens REAL NOT NULL,
		last_refill INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_client_id ON rate_limits(client_id)
	`

	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}

	return &LimiterStore{db: db}, nil
}

func (s *LimiterStore) Close() error {
	return s.db.Close()
}

func (s *LimiterStore) GetClient(clientID string) (*models.ClientState, error) {
	var tokens float64
	var lastRefill int64

	err := s.db.QueryRow(
		"SELECT tokens, last_refill FROM rate_limits WHERE client_id",
		clientID,
	).Scan(&tokens, &lastRefill)

	if err == sql.ErrNoRows {
		//New client - return nil, not an error
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &models.ClientState{
		ClientID:   clientID,
		Tokens:     tokens,
		LastRefill: time.Unix(lastRefill, 0),
	}, nil
}

func (s *LimiterStore) UpdateClient(client *models.ClientState) error {
	_, err := s.db.Exec(`
	INSERT INTO rate_limits (client_id, tokens, last_refill)
	VALUES (?, ?, ?)
	ON CONFLICT(client_id) DO UPDATE SET
	tokens = excluded.tokens,
	last_refill = excluded.last_refill
	`, client.ClientID, client.Tokens, client.LastRefill.Unix())

	return err
}

func (s *LimiterStore) GetAllClients() ([]models.ClientState, error) {
	rows, err := s.db.Query("SELECT client_id, tokens, last_refill FROM rate_limits")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var clients []models.ClientState
	for rows.Next() {
		var clientID string
		var tokens float64
		var lastRefill int64

		if err := rows.Scan(&clientID, &tokens, &lastRefill); err != nil {
			return nil, err
		}

		clients = append(clients, models.ClientState{
			ClientID:   clientID,
			Tokens:     tokens,
			LastRefill: time.Unix(lastRefill, 0),
		})
	}

	return clients, rows.Err()
}

func (s *LimiterStore) DeleteAllClients() error {
	_, err := s.db.Exec("DELETE FROM rate_limits")
	return err
}
