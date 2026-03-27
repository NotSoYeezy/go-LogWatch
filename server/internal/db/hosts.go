package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/logwatch/server/internal/models"
)

type HostStore struct {
	pool *pgxpool.Pool
}

func NewHostStore(pool *pgxpool.Pool) *HostStore {
	return &HostStore{pool: pool}
}

func (s *HostStore) Register(ctx context.Context, name, token string, tags map[string]any, ip string) (string, error) {
	hash := hashAgentToken(token)
	tagsJSON, _ := json.Marshal(tags)

	slog.Debug("registering host", "name", name, "hash_prefix", hash[:12], "ip", ip)

	var id string
	var err error
	if ip != "" {
		err = s.pool.QueryRow(ctx, `
			INSERT INTO hosts(name, token_hash, tags, status, ip)
			VALUES($1, $2, $3, 'ACTIVE', $4::inet)
			ON CONFLICT(token_hash) DO UPDATE
				SET name = EXCLUDED.name, tags = EXCLUDED.tags, status = 'ACTIVE', ip = EXCLUDED.ip
			RETURNING id`, name, hash, string(tagsJSON), ip,
		).Scan(&id)
	} else {
		err = s.pool.QueryRow(ctx, `
			INSERT INTO hosts(name, token_hash, tags, status)
			VALUES($1, $2, $3, 'ACTIVE')
			ON CONFLICT(token_hash) DO UPDATE
				SET name = EXCLUDED.name, tags = EXCLUDED.tags, status = 'ACTIVE'
			RETURNING id`, name, hash, string(tagsJSON),
		).Scan(&id)
	}
	if err != nil {
		return "", fmt.Errorf("register host: %w", err)
	}
	slog.Info("host registered", "name", name, "id", id, "hash_prefix", hash[:12])
	return id, nil
}

func (s *HostStore) Heartbeat(ctx context.Context, hostID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE hosts SET last_seen = NOW(), status = 'ACTIVE' WHERE id = $1`, hostID)
	return err
}

func (s *HostStore) GetByToken(ctx context.Context, token string) (*models.Host, error) {
	hash := hashAgentToken(token)
	return s.getByTokenHash(ctx, hash)
}

func (s *HostStore) getByTokenHash(ctx context.Context, hash string) (*models.Host, error) {
	var h models.Host
	var lastSeen *time.Time
	var tagsJSON []byte

	err := s.pool.QueryRow(ctx, `
		SELECT id, name, status, COALESCE(ip::text, ''), COALESCE(agent_version,''), tags, last_seen, created_at
		FROM hosts WHERE token_hash = $1 AND disabled = FALSE`, hash,
	).Scan(&h.ID, &h.Name, &h.Status, &h.IP, &h.AgentVersion, &tagsJSON, &lastSeen, &h.CreatedAt)
	if err != nil {
		return nil, err
	}
	h.LastSeen = lastSeen
	json.Unmarshal(tagsJSON, &h.Tags)
	return &h, nil
}

func (s *HostStore) List(ctx context.Context) ([]*models.Host, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, status, COALESCE(ip::text, ''), COALESCE(agent_version,''), tags, last_seen, created_at
		FROM hosts WHERE disabled = FALSE ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hosts []*models.Host
	for rows.Next() {
		var h models.Host
		var lastSeen *time.Time
		var tagsJSON []byte
		if err := rows.Scan(&h.ID, &h.Name, &h.Status, &h.IP, &h.AgentVersion, &tagsJSON, &lastSeen, &h.CreatedAt); err != nil {
			return nil, err
		}
		h.LastSeen = lastSeen
		json.Unmarshal(tagsJSON, &h.Tags)
		// Recompute status from last_seen
		h.Status = computeStatus(h.Status, lastSeen)
		hosts = append(hosts, &h)
	}
	return hosts, rows.Err()
}

func (s *HostStore) UpdateStatuses(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE hosts SET status =
			CASE
				WHEN last_seen IS NULL THEN status
				WHEN NOW() - last_seen < INTERVAL '60 seconds' THEN 'ACTIVE'
				WHEN NOW() - last_seen < INTERVAL '300 seconds' THEN 'WARNING'
				ELSE 'DEAD'
			END
		WHERE disabled = FALSE AND status NOT IN ('NEW', 'DISABLED')`)
	return err
}

func computeStatus(current string, lastSeen *time.Time) string {
	if lastSeen == nil {
		return current
	}
	since := time.Since(*lastSeen)
	switch {
	case since < 60*time.Second:
		return "ACTIVE"
	case since < 300*time.Second:
		return "WARNING"
	default:
		return "DEAD"
	}
}

func hashAgentToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
