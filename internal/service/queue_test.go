package service

import (
	"context"
	"github.com/jmoiron/sqlx"
	"os"
	"sync"
	"testing"
)

func TestJoinValidation(t *testing.T) {
	s := QueueService{}
	if _, err := s.JoinQueue(context.Background(), JoinQueueRequest{1, 1, "  ", "12", 20}); err != ErrValidation {
		t.Fatal(err)
	}
}

// Run against a migrated, disposable database.
func TestQueueLifecycle(t *testing.T) {
	url := os.Getenv("QUEUE_TEST_URL")
	if url == "" {
		t.Skip("set QUEUE_TEST_URL")
	}
	db, err := sqlx.Connect("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var branch, master int64
	if err = db.Get(&branch, "INSERT INTO branches(name,address,working_hours) VALUES('test','test','test') RETURNING id"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DELETE FROM branches WHERE id=$1", branch)
	if err = db.Get(&master, "INSERT INTO masters(branch_id,name) VALUES($1,'test') RETURNING id", branch); err != nil {
		t.Fatal(err)
	}
	s := QueueService{DB: db}
	ctx := context.Background()
	var wg sync.WaitGroup
	for _, tel := range []string{"test1", "test2", "test3"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.JoinQueue(ctx, JoinQueueRequest{branch, master, "test", tel, 20}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	q, err := s.GetMasterQueue(ctx, master)
	if err != nil || len(q) != 3 || q[2].EstimatedWaitTimeMin != 40 {
		t.Fatal(q, err)
	}
	if _, err = s.CallClient(ctx, master, q[0].ID); err != nil {
		t.Fatal(err)
	}
	if action, _, err := s.RejectClient(ctx, master, q[0].ID); err != nil || action != "swapped" {
		t.Fatal(action, err)
	}
	e, err := s.GetQueueStatus(ctx, q[0].ID)
	if err != nil || e.EstimatedWaitTimeMin != 20 || e.CalledAt != nil || e.ClientPhone != "" {
		t.Fatal(e, err)
	}
	id := q[1].ID
	if _, err = s.CallClient(ctx, master, id); err != nil {
		t.Fatal(err)
	}
	if _, err = s.StartService(ctx, master, id); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CompleteService(ctx, master, id, 15.75, `test "card"`); err != nil {
		t.Fatal(err)
	}
	e, err = s.GetQueueStatus(ctx, q[0].ID)
	if err != nil || e.EstimatedWaitTimeMin != 0 {
		t.Fatal(e, err)
	}
}
