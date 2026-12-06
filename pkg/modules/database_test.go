package modules

import (
	"math"
	"strings"
	"testing"

	"plain/pkg/value"
)

func TestDatabaseOpenExecuteQueryAndClose(t *testing.T) {
	db := callDatabase(t, "Open", value.NewString(":memory:"))
	if db.Type != value.ValDatabase {
		t.Fatalf("Database.Open() type = %s, want Database", db.Type)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			if _, err := databaseClose([]value.Value{db}); err != nil {
				t.Errorf("Database.Close() cleanup: %v", err)
			}
		}
	})
	journalMode := callDatabase(t, "Query", db, value.NewString("PRAGMA journal_mode"))
	if got := journalMode.Obj.([]value.Value)[0].Obj.(map[string]value.Value)["journal_mode"].Str; got != "memory" {
		t.Fatalf("in-memory journal mode = %q, want memory", got)
	}

	callDatabase(t, "Execute", db, value.NewString(
		"CREATE TABLE people (id INTEGER PRIMARY KEY, name TEXT, score REAL, enabled INTEGER, note TEXT)"))
	insert := callDatabase(t, "Execute", db,
		value.NewString("INSERT INTO people(name, score, enabled, note) VALUES (?, ?, ?, ?)"),
		value.NewString("Ada"), value.NewNumeric(12.5), value.NewBoolean(true), value.NewNone())
	insertFields := insert.Obj.(map[string]value.Value)
	if insertFields["RowsAffected"].Num != 1 || insertFields["LastInsertID"].Num != 1 {
		t.Fatalf("insert result = %v", insert)
	}

	rows := callDatabase(t, "Query", db,
		value.NewString("SELECT id, name, score, enabled, note FROM people WHERE name = ?"),
		value.NewString("Ada")).Obj.([]value.Value)
	if len(rows) != 1 {
		t.Fatalf("query returned %d rows, want 1", len(rows))
	}
	fields := rows[0].Obj.(map[string]value.Value)
	if fields["id"].Type != value.ValNumeric || fields["id"].Num != 1 ||
		fields["name"].Type != value.ValString || fields["name"].Str != "Ada" ||
		fields["score"].Type != value.ValNumeric || fields["score"].Num != 12.5 ||
		fields["enabled"].Type != value.ValNumeric || fields["enabled"].Num != 1 ||
		fields["note"].Type != value.ValNone {
		t.Fatalf("query row = %v", fields)
	}

	if _, err := invokeDatabase("Close", db); err != nil {
		t.Fatalf("Database.Close() failed: %v", err)
	}
	closed = true
	if _, err := invokeDatabase("Query", db, value.NewString("SELECT 1")); err == nil ||
		!strings.Contains(err.Error(), "database is closed") {
		t.Fatalf("query after close error = %v", err)
	}
}

func TestDatabaseTransactionsCommitAndRollback(t *testing.T) {
	db := callDatabase(t, "Open", value.NewString(":memory:"))
	t.Cleanup(func() {
		if _, err := databaseClose([]value.Value{db}); err != nil {
			t.Errorf("Database.Close() cleanup: %v", err)
		}
	})
	callDatabase(t, "Execute", db, value.NewString("CREATE TABLE items (name TEXT)"))

	rollback := callDatabase(t, "BeginTx", db)
	callDatabase(t, "Execute", rollback, value.NewString("INSERT INTO items VALUES (?)"), value.NewString("discard"))
	callDatabase(t, "Rollback", rollback)
	if got := callDatabase(t, "Query", db, value.NewString("SELECT name FROM items")); len(got.Obj.([]value.Value)) != 0 {
		t.Fatalf("rollback left rows: %v", got)
	}
	if _, err := invokeDatabase("Execute", rollback, value.NewString("INSERT INTO items VALUES ('again')")); err == nil {
		t.Fatal("Database.Execute() accepted a closed Transaction")
	}

	commit := callDatabase(t, "BeginTx", db)
	callDatabase(t, "Execute", commit, value.NewString("INSERT INTO items VALUES (?)"), value.NewString("persist"))
	callDatabase(t, "Commit", commit)
	rows := callDatabase(t, "Query", db, value.NewString("SELECT name FROM items")).Obj.([]value.Value)
	if len(rows) != 1 || rows[0].Obj.(map[string]value.Value)["name"].Str != "persist" {
		t.Fatalf("committed rows = %v", rows)
	}
}

func TestDatabaseFilePersistenceAndConnectAlias(t *testing.T) {
	path := t.TempDir() + "/plain-test.sqlite"
	db := callDatabase(t, "Connect", value.NewString(path))
	assertDatabaseJournalMode(t, db, "wal")
	callDatabase(t, "Execute", db, value.NewString("CREATE TABLE values_table (value TEXT)"))
	callDatabase(t, "Execute", db, value.NewString("INSERT INTO values_table VALUES (?)"), value.NewString("saved"))
	callDatabase(t, "Close", db)

	reopened := callDatabase(t, "Open", value.NewString(path))
	assertDatabaseJournalMode(t, reopened, "wal")
	t.Cleanup(func() {
		if _, err := databaseClose([]value.Value{reopened}); err != nil {
			t.Errorf("Database.Close() cleanup: %v", err)
		}
	})
	rows := callDatabase(t, "Query", reopened, value.NewString("SELECT value FROM values_table")).Obj.([]value.Value)
	if len(rows) != 1 || rows[0].Obj.(map[string]value.Value)["value"].Str != "saved" {
		t.Fatalf("reopened rows = %v", rows)
	}
}

func TestDatabaseRejectsInvalidParametersAndUnsupportedResults(t *testing.T) {
	db := callDatabase(t, "Open", value.NewString(":memory:"))
	t.Cleanup(func() {
		if _, err := databaseClose([]value.Value{db}); err != nil {
			t.Errorf("Database.Close() cleanup: %v", err)
		}
	})
	tests := []struct {
		name string
		args []value.Value
		want string
	}{
		{"composite parameter", []value.Value{db, value.NewString("SELECT ?"), {Type: value.ValList, Obj: []value.Value{}}}, "parameter 1 has unsupported type List"},
		{"non-finite parameter", []value.Value{db, value.NewString("SELECT ?"), value.NewNumeric(math.Inf(1))}, "must be a finite Numeric"},
		{"bad SQL", []value.Value{db, value.NewString("SELECT FROM")}, "Database.Query() failed"},
		{"duplicate column", []value.Value{db, value.NewString("SELECT 1 AS item, 2 AS item")}, "duplicate column name"},
		{"blob result", []value.Value{db, value.NewString("SELECT x'0102' AS data")}, "BLOB values are not supported"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := invokeDatabase("Query", test.args...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Database.Query() error = %v, want %q", err, test.want)
			}
		})
	}
}

func assertDatabaseJournalMode(t *testing.T, db value.Value, want string) {
	t.Helper()
	rows := callDatabase(t, "Query", db, value.NewString("PRAGMA journal_mode")).Obj.([]value.Value)
	if len(rows) != 1 {
		t.Fatalf("journal mode query returned %d rows", len(rows))
	}
	if got := rows[0].Obj.(map[string]value.Value)["journal_mode"].Str; got != want {
		t.Fatalf("journal mode = %q, want %q", got, want)
	}
}

func callDatabase(t *testing.T, name string, args ...value.Value) value.Value {
	t.Helper()
	got, err := invokeDatabase(name, args...)
	if err != nil {
		t.Fatalf("Database.%s() error: %v", name, err)
	}
	return got
}

func invokeDatabase(name string, args ...value.Value) (value.Value, error) {
	exports := GetDatabaseModule().Obj.(map[string]value.Value)
	builtin := exports[name].Obj.(value.BuiltinFunction)
	return builtin(args)
}
