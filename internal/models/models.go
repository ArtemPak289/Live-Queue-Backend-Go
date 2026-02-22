package models

import "time"

type Branch struct {
	ID           int64     `db:"id" json:"id"`
	Name         string    `db:"name" json:"name"`
	Address      string    `db:"address" json:"address"`
	WorkingHours string    `db:"working_hours" json:"working_hours"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
}

type Master struct {
	ID        int64     `db:"id" json:"id"`
	BranchID  int64     `db:"branch_id" json:"branch_id"`
	Name      string    `db:"name" json:"name"`
	Status    string    `db:"status" json:"status"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

type Client struct {
	ID            int64      `db:"id" json:"id"`
	Name          string     `db:"name" json:"name"`
	Phone         string     `db:"phone" json:"phone"`
	LastVisitDate *time.Time `db:"last_visit_date" json:"last_visit_date"`
	CreatedAt     time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time  `db:"updated_at" json:"updated_at"`
}

type QueueEntry struct {
	ID                   int64      `db:"id" json:"id"`
	BranchID             int64      `db:"branch_id" json:"branch_id"`
	MasterID             int64      `db:"master_id" json:"master_id"`
	ClientID             int64      `db:"client_id" json:"client_id"`
	Status               string     `db:"status" json:"status"`
	Position             int        `db:"position" json:"position"`
	SwappedCount         int        `db:"swapped_count" json:"swapped_count"`
	ServiceDurationMin   int        `db:"service_duration_min" json:"service_duration_min"`
	EstimatedWaitTimeMin int        `db:"estimated_wait_time_min" json:"estimated_wait_time_min"`
	CalledAt             *time.Time `db:"called_at" json:"called_at"`
	CreatedAt            time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt            time.Time  `db:"updated_at" json:"updated_at"`
}

type QueueEntryWithClient struct {
	QueueEntry
	ClientName  string `db:"client_name" json:"client_name"`
	ClientPhone string `db:"client_phone" json:"client_phone"`
}

type Payment struct {
	ID           int64     `db:"id" json:"id"`
	QueueEntryID int64     `db:"queue_entry_id" json:"queue_entry_id"`
	Amount       float64   `db:"amount" json:"amount"`
	Method       string    `db:"method" json:"method"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
}

type MasterAction struct {
	ID           int64     `db:"id" json:"id"`
	MasterID     int64     `db:"master_id" json:"master_id"`
	QueueEntryID *int64    `db:"queue_entry_id" json:"queue_entry_id"`
	ActionType   string    `db:"action_type" json:"action_type"`
	Metadata     string    `db:"metadata" json:"metadata"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
}
