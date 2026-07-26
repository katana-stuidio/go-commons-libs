package sqlite

import (
	"fmt"
	"sync"
	"testing"
)

func TestNewInMemory(t *testing.T) {
	db, err := NewInMemory()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})

	if _, err := db.Exec("CREATE TABLE test (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec("INSERT INTO test (id) VALUES (1)"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	var id int
	if err := db.Get(&id, "SELECT id FROM test"); err != nil {
		t.Fatalf("select: %v", err)
	}
	if id != 1 {
		t.Errorf("id = %d, want 1", id)
	}
}

func TestNewInMemory_Isolation(t *testing.T) {
	db1, err := NewInMemory()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	t.Cleanup(func() {
		if err := db1.Close(); err != nil {
			t.Errorf("close db1: %v", err)
		}
	})

	db2, err := NewInMemory()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	t.Cleanup(func() {
		if err := db2.Close(); err != nil {
			t.Errorf("close db2: %v", err)
		}
	})

	if _, err := db1.Exec("CREATE TABLE only_db1 (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatalf("create table on db1: %v", err)
	}

	var count int
	err = db2.Get(&count, "SELECT count(*) FROM sqlite_master WHERE name = 'only_db1'")
	if err != nil {
		t.Fatalf("inspect db2 schema: %v", err)
	}
	if count != 0 {
		t.Errorf("db2 sees db1 table: count = %d, want 0", count)
	}
}

func TestNewInMemory_ConcurrentAccess(t *testing.T) {
	db, err := NewInMemory()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close db: %v", err)
		}
	})

	if _, err := db.Exec("CREATE TABLE events (id INTEGER PRIMARY KEY, val TEXT)"); err != nil {
		t.Fatalf("create table: %v", err)
	}

	// With an uncapped pool, each new connection would open a distinct empty
	// in-memory database and these concurrent operations would fail with
	// "no such table: events".
	const workers = 32
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := db.Exec("INSERT INTO events (val) VALUES (?)", fmt.Sprintf("v%d", i)); err != nil {
				errs <- fmt.Errorf("worker %d insert: %w", i, err)
				return
			}
			var count int
			if err := db.Get(&count, "SELECT count(*) FROM events"); err != nil {
				errs <- fmt.Errorf("worker %d select: %w", i, err)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	var total int
	if err := db.Get(&total, "SELECT count(*) FROM events"); err != nil {
		t.Fatalf("final count: %v", err)
	}
	if total != workers {
		t.Errorf("total = %d, want %d", total, workers)
	}
}
