package sqlite

import (
	"testing"
)

func TestNewInMemory(t *testing.T) {
	db, err := NewInMemory()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()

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
