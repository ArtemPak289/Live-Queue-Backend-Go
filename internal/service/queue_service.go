package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"turgunov-queue/internal/models"
)

type QueueService struct {
	DB *sqlx.DB
}

type JoinQueueRequest struct {
	BranchID           int64
	MasterID           int64
	ClientName         string
	ClientPhone        string
	ServiceDurationMin int
}

type JoinQueueResponse struct {
	Entry                models.QueueEntry
	EstimatedWaitTimeMin int
}

type QueueEntryView struct {
	ID                   int64      `db:"id" json:"id"`
	BranchID             int64      `db:"branch_id" json:"branch_id"`
	MasterID             int64      `db:"master_id" json:"master_id"`
	MasterName           string     `db:"master_name" json:"master_name"`
	Status               string     `db:"status" json:"status"`
	Position             int        `db:"position" json:"position"`
	ServiceDurationMin   int        `db:"service_duration_min" json:"service_duration_min"`
	EstimatedWaitTimeMin int        `db:"estimated_wait_time_min" json:"estimated_wait_time_min"`
	CalledAt             *time.Time `db:"called_at" json:"called_at"`
}

type MasterWithWait struct {
	ID                   int64  `db:"id" json:"id"`
	BranchID             int64  `db:"branch_id" json:"branch_id"`
	Name                 string `db:"name" json:"name"`
	Status               string `db:"status" json:"status"`
	EstimatedWaitTimeMin int    `db:"estimated_wait_time_min" json:"estimated_wait_time_min"`
}

type RetentionStats struct {
	TotalClients     int `json:"total_clients"`
	ReturningClients int `json:"returning_clients"`
	RetentionRatePct int `json:"retention_rate_pct"`
}

type DailyStatsRow struct {
	BranchID    int64   `db:"branch_id" json:"branch_id"`
	BranchName  string  `db:"branch_name" json:"branch_name"`
	TotalAmount float64 `db:"total_amount" json:"total_amount"`
	Clients     int     `db:"clients" json:"clients"`
}

func (s *QueueService) JoinQueue(ctx context.Context, req JoinQueueRequest) (JoinQueueResponse, error) {
	req.ClientName = strings.TrimSpace(req.ClientName)
	req.ClientPhone = strings.TrimSpace(req.ClientPhone)
	if len(req.ClientName) > 160 || len(req.ClientPhone) > 40 || req.ServiceDurationMin > 1440 || req.BranchID <= 0 || req.MasterID <= 0 || req.ClientName == "" || req.ClientPhone == "" || req.ServiceDurationMin <= 0 {
		return JoinQueueResponse{}, ErrValidation
	}

	var resp JoinQueueResponse
	err := withTx(ctx, s.DB, sql.LevelReadCommitted, func(tx *sqlx.Tx) error {
		var masterBranchID int64
		var masterStatus string
		if err := tx.QueryRowxContext(ctx, "SELECT branch_id,status FROM masters WHERE id=$1 FOR UPDATE", req.MasterID).Scan(&masterBranchID, &masterStatus); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if masterBranchID != req.BranchID {
			return ErrValidation
		}
		if masterStatus == "break" {
			return ErrInvalidState
		}

		var clientID int64
		err := tx.GetContext(ctx, &clientID,
			"INSERT INTO clients (name, phone) VALUES ($1,$2) ON CONFLICT (phone) DO UPDATE SET name=EXCLUDED.name, updated_at=now() RETURNING id",
			req.ClientName, req.ClientPhone,
		)
		if err != nil {
			return err
		}

		var maxPos sql.NullInt64
		var totalWait sql.NullInt64
		err = tx.QueryRowxContext(ctx,
			"SELECT COALESCE(MAX(position),0) AS max_pos, COALESCE(SUM(service_duration_min),0) AS total_wait FROM queue_entries WHERE master_id=$1 AND status IN ('waiting','called','in_progress')",
			req.MasterID,
		).Scan(&maxPos, &totalWait)
		if err != nil {
			return err
		}

		position := int(maxPos.Int64) + 1
		estimatedWait := int(totalWait.Int64)

		var entry models.QueueEntry
		err = tx.GetContext(ctx, &entry,
			`INSERT INTO queue_entries (branch_id, master_id, client_id, status, position, swapped_count, service_duration_min, estimated_wait_time_min)
			 VALUES ($1,$2,$3,'waiting',$4,0,$5,$6)
			 RETURNING *`,
			req.BranchID, req.MasterID, clientID, position, req.ServiceDurationMin, estimatedWait,
		)
		if err != nil {
			return err
		}

		resp = JoinQueueResponse{Entry: entry, EstimatedWaitTimeMin: estimatedWait}
		return nil
	})
	if err != nil {
		return JoinQueueResponse{}, err
	}
	return resp, nil
}

func (s *QueueService) GetMasterQueue(ctx context.Context, masterID int64) ([]models.QueueEntryWithClient, error) {
	rows := []models.QueueEntryWithClient{}
	query := `
SELECT
  qe.id,
  qe.branch_id,
  qe.master_id,
  qe.client_id,
  qe.status,
  qe.position,
  qe.swapped_count,
  qe.service_duration_min,
  c.name AS client_name,
  c.phone AS client_phone,
  COALESCE(SUM(qe.service_duration_min) OVER (PARTITION BY qe.master_id ORDER BY qe.position ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0)
    AS estimated_wait_time_min,
  qe.called_at,
  qe.created_at,
  qe.updated_at
FROM queue_entries qe
JOIN clients c ON c.id = qe.client_id
WHERE qe.master_id = $1 AND qe.status IN ('waiting','called','in_progress')
ORDER BY qe.position`
	if err := s.DB.SelectContext(ctx, &rows, query, masterID); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *QueueService) GetBranchQueue(ctx context.Context, branchID int64) ([]QueueEntryView, error) {
	rows := []QueueEntryView{}
	query := `
SELECT
  qe.id,
  qe.branch_id,
  qe.master_id,
  m.name AS master_name,
  qe.status,
  qe.position,
  qe.service_duration_min,
  COALESCE(SUM(qe.service_duration_min) OVER (PARTITION BY qe.master_id ORDER BY qe.position ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0)
    AS estimated_wait_time_min,
  qe.called_at
FROM queue_entries qe
JOIN masters m ON m.id = qe.master_id
WHERE qe.branch_id = $1 AND qe.status IN ('waiting','called','in_progress')
ORDER BY qe.master_id, qe.position`
	if err := s.DB.SelectContext(ctx, &rows, query, branchID); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *QueueService) GetBranchMasters(ctx context.Context, branchID int64) ([]MasterWithWait, error) {
	rows := []MasterWithWait{}
	query := `
SELECT
  m.id,
  m.branch_id,
  m.name,
  m.status,
  COALESCE(SUM(qe.service_duration_min) FILTER (WHERE qe.status IN ('waiting','called','in_progress')),0) AS estimated_wait_time_min
FROM masters m
LEFT JOIN queue_entries qe ON qe.master_id = m.id
WHERE m.branch_id = $1
GROUP BY m.id
ORDER BY m.id`
	if err := s.DB.SelectContext(ctx, &rows, query, branchID); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *QueueService) GetQueueStatus(ctx context.Context, entryID int64) (models.QueueEntryWithClient, error) {
	var entry models.QueueEntryWithClient
	query := `
SELECT qe.id,qe.branch_id,qe.master_id,qe.status,qe.position,qe.called_at,qe.service_duration_min,
COALESCE((SELECT SUM(prev.service_duration_min) FROM queue_entries prev
WHERE qe.status='waiting' AND prev.master_id=qe.master_id AND prev.position<qe.position
AND prev.status IN ('waiting','called','in_progress')),0) AS estimated_wait_time_min
FROM queue_entries qe WHERE qe.id=$1`
	if err := s.DB.GetContext(ctx, &entry, query, entryID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.QueueEntryWithClient{}, ErrNotFound
		}
		return models.QueueEntryWithClient{}, err
	}
	return entry, nil
}

func (s *QueueService) GetMaster(ctx context.Context, masterID int64) (models.Master, error) {
	var master models.Master
	if err := s.DB.GetContext(ctx, &master, "SELECT * FROM masters WHERE id=$1", masterID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Master{}, ErrNotFound
		}
		return models.Master{}, err
	}
	return master, nil
}

func (s *QueueService) CallClient(ctx context.Context, masterID, entryID int64) (models.QueueEntryWithClient, error) {
	var entry models.QueueEntryWithClient
	query := `
UPDATE queue_entries
SET status = 'called', called_at = now(), updated_at = now()
WHERE id = $1 AND master_id = $2 AND status = 'waiting'
RETURNING *`
	if err := s.DB.GetContext(ctx, &entry.QueueEntry, query, entryID, masterID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.QueueEntryWithClient{}, ErrInvalidState
		}
		return models.QueueEntryWithClient{}, err
	}
	if err := s.DB.GetContext(ctx, &entry, `SELECT qe.*, c.name AS client_name, c.phone AS client_phone FROM queue_entries qe JOIN clients c ON c.id=qe.client_id WHERE qe.id=$1`, entryID); err != nil {
		return models.QueueEntryWithClient{}, err
	}
	if err := s.logMasterAction(ctx, masterID, &entryID, "call", `{"entry_id":`+fmt.Sprintf("%d", entryID)+`}`); err != nil {
		return models.QueueEntryWithClient{}, err
	}
	return entry, nil
}

func (s *QueueService) StartService(ctx context.Context, masterID, entryID int64) (int64, error) {
	var branchID int64
	if err := s.DB.GetContext(ctx, &branchID,
		"UPDATE queue_entries SET status='in_progress', updated_at=now() WHERE id=$1 AND master_id=$2 AND status='called' RETURNING branch_id",
		entryID, masterID,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrInvalidState
		}
		return 0, err
	}
	if err := s.logMasterAction(ctx, masterID, &entryID, "start", `{"entry_id":`+fmt.Sprintf("%d", entryID)+`}`); err != nil {
		return 0, err
	}
	return branchID, nil
}

func (s *QueueService) RejectClient(ctx context.Context, masterID, entryID int64) (string, int64, error) {
	var action string
	var branchID int64
	err := withTx(ctx, s.DB, sql.LevelSerializable, func(tx *sqlx.Tx) error {
		var entry models.QueueEntry
		if err := tx.GetContext(ctx, &entry, "SELECT * FROM queue_entries WHERE id=$1 AND master_id=$2 FOR UPDATE", entryID, masterID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if entry.Status != "waiting" && entry.Status != "called" {
			return ErrInvalidState
		}
		branchID = entry.BranchID

		if entry.SwappedCount >= 1 {
			_, err := tx.ExecContext(ctx, "UPDATE queue_entries SET status='rejected', updated_at=now() WHERE id=$1", entryID)
			if err != nil {
				return err
			}
			action = "rejected"
			return nil
		}

		var nextID int64
		var nextPos int
		err := tx.QueryRowxContext(ctx,
			"SELECT id, position FROM queue_entries WHERE master_id=$1 AND status='waiting' AND position > $2 ORDER BY position ASC LIMIT 1 FOR UPDATE",
			masterID, entry.Position,
		).Scan(&nextID, &nextPos)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				_, err = tx.ExecContext(ctx, "UPDATE queue_entries SET status='rejected', updated_at=now() WHERE id=$1", entryID)
				if err != nil {
					return err
				}
				action = "rejected"
				return nil
			}
			return err
		}

		// Free this slot first. PostgreSQL checks partial unique indexes row by row.
		if _, err := tx.ExecContext(ctx, "UPDATE queue_entries SET position=0 WHERE id=$1", entryID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE queue_entries SET position=$2,updated_at=now() WHERE id=$1", nextID, entry.Position); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE queue_entries SET position=$2,status='waiting',called_at=NULL,swapped_count=swapped_count+1,updated_at=now() WHERE id=$1", entryID, nextPos); err != nil {
			return err
		}
		action = "swapped"
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	if err := s.logMasterAction(ctx, masterID, &entryID, "reject", `{"entry_id":`+fmt.Sprintf("%d", entryID)+`,"result":"`+action+`"}`); err != nil {
		return "", 0, err
	}
	return action, branchID, nil
}

func (s *QueueService) CompleteService(ctx context.Context, masterID, entryID int64, amount float64, method string) (int64, error) {
	method = strings.TrimSpace(method)
	if amount < 0.01 || amount > 99999999.99 || method == "" || len(method) > 60 {
		return 0, ErrValidation
	}
	var branchID int64
	err := withTx(ctx, s.DB, sql.LevelSerializable, func(tx *sqlx.Tx) error {
		var entry models.QueueEntry
		if err := tx.GetContext(ctx, &entry, "SELECT * FROM queue_entries WHERE id=$1 AND master_id=$2 FOR UPDATE", entryID, masterID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if entry.Status != "in_progress" {
			return ErrInvalidState
		}
		branchID = entry.BranchID

		if _, err := tx.ExecContext(ctx, "UPDATE queue_entries SET status='completed', updated_at=now() WHERE id=$1", entryID); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, "INSERT INTO payments (queue_entry_id, amount, method) VALUES ($1,$2,$3)", entryID, amount, method); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, "UPDATE clients SET last_visit_date=now(), updated_at=now() WHERE id=$1", entry.ClientID); err != nil {
			return err
		}

		meta, err := json.Marshal(map[string]any{"entry_id": entryID, "amount": amount, "method": method})
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO master_actions (master_id,queue_entry_id,action_type,metadata) VALUES ($1,$2,'complete',$3)", masterID, entryID, string(meta))
		return err
	})
	if err != nil {
		return 0, err
	}
	return branchID, nil
}

func (s *QueueService) GetRetentionStats(ctx context.Context) (RetentionStats, error) {
	var total int
	var returning int
	if err := s.DB.GetContext(ctx, &total, "SELECT COUNT(*) FROM clients"); err != nil {
		return RetentionStats{}, err
	}
	if err := s.DB.GetContext(ctx, &returning, "SELECT COUNT(*) FROM (SELECT client_id, COUNT(*) AS cnt FROM queue_entries WHERE status='completed' GROUP BY client_id HAVING COUNT(*) > 1) t"); err != nil {
		return RetentionStats{}, err
	}
	rate := 0
	if total > 0 {
		rate = int((float64(returning) / float64(total)) * 100.0)
	}
	return RetentionStats{TotalClients: total, ReturningClients: returning, RetentionRatePct: rate}, nil
}

func (s *QueueService) GetDailyStats(ctx context.Context, date time.Time) ([]DailyStatsRow, error) {
	rows := []DailyStatsRow{}
	start := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	query := `
SELECT
  b.id AS branch_id,
  b.name AS branch_name,
  COALESCE(SUM(p.amount),0) AS total_amount,
  COALESCE(COUNT(DISTINCT qe.client_id),0) AS clients
FROM branches b
LEFT JOIN queue_entries qe ON qe.branch_id = b.id AND qe.status='completed' AND qe.updated_at >= $1 AND qe.updated_at < $2
LEFT JOIN payments p ON p.queue_entry_id = qe.id
GROUP BY b.id
ORDER BY b.id`
	if err := s.DB.SelectContext(ctx, &rows, query, start, end); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *QueueService) AutoMarkNoShow(ctx context.Context, noShowMinutes int) ([]int64, error) {
	if noShowMinutes <= 0 {
		return nil, nil
	}
	interval := fmt.Sprintf("%d minutes", noShowMinutes)
	branchIDs := []int64{}
	var rows []struct {
		ID       int64 `db:"id"`
		BranchID int64 `db:"branch_id"`
		MasterID int64 `db:"master_id"`
	}

	if err := s.DB.SelectContext(ctx, &rows, "UPDATE queue_entries SET status='no_show', updated_at=now() WHERE status='called' AND called_at < now() - $1::interval RETURNING id, branch_id, master_id", interval); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	for _, row := range rows {
		branchIDs = append(branchIDs, row.BranchID)
		_ = s.logMasterAction(ctx, row.MasterID, &row.ID, "no_show_auto", `{"entry_id":`+fmt.Sprintf("%d", row.ID)+`}`)
	}
	return branchIDs, nil
}

func (s *QueueService) logMasterAction(ctx context.Context, masterID int64, entryID *int64, action, metadata string) error {
	_, err := s.DB.ExecContext(ctx, "INSERT INTO master_actions (master_id, queue_entry_id, action_type, metadata) VALUES ($1,$2,$3,$4)", masterID, entryID, action, metadata)
	return err
}

func withTx(ctx context.Context, db *sqlx.DB, level sql.IsolationLevel, fn func(*sqlx.Tx) error) error {
	var lastErr error
	for i := 0; i < 3; i++ {
		tx, err := db.BeginTxx(ctx, &sql.TxOptions{Isolation: level})
		if err != nil {
			return err
		}
		err = fn(tx)
		if err != nil {
			_ = tx.Rollback()
			if isRetryable(err) {
				lastErr = err
				continue
			}
			return err
		}
		if err := tx.Commit(); err != nil {
			if isRetryable(err) {
				lastErr = err
				continue
			}
			return err
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("transaction failed after retries")
}

func isRetryable(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		if pqErr.Code == "40001" || pqErr.Code == "23505" {
			return true
		}
	}
	return false
}

func (s *QueueService) Branches(ctx context.Context) ([]models.Branch, error) {
	rows := []models.Branch{}
	err := s.DB.SelectContext(ctx, &rows, "SELECT * FROM branches ORDER BY name,id")
	return rows, err
}
