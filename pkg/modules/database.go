package modules

import (
	"database/sql"
	"fmt"
	"math"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
	"plain/pkg/value"
)

type DatabaseHandle struct {
	mu     sync.Mutex
	db     *sql.DB
	closed bool
}

type TransactionHandle struct {
	mu     sync.Mutex
	tx     *sql.Tx
	closed bool
}

type databaseExecutor interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
}

func GetDatabaseModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"BeginTx":  {Type: value.ValBuiltin, Obj: value.BuiltinFunction(databaseBeginTx)},
			"Close":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(databaseClose)},
			"Commit":   {Type: value.ValBuiltin, Obj: value.BuiltinFunction(databaseCommit)},
			"Connect":  {Type: value.ValBuiltin, Obj: value.BuiltinFunction(databaseOpen)},
			"Execute":  {Type: value.ValBuiltin, Obj: value.BuiltinFunction(databaseExecute)},
			"Open":     {Type: value.ValBuiltin, Obj: value.BuiltinFunction(databaseOpen)},
			"Query":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(databaseQuery)},
			"Rollback": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(databaseRollback)},
		},
	}
}

func databaseOpen(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValString || args[0].Str == "" {
		return value.NewNone(), fmt.Errorf("Database.Open() requires (String path)")
	}
	db, err := sql.Open("sqlite", args[0].Str)
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Open() failed: %w", err)
	}
	// A single pooled connection keeps :memory: databases stable across calls.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return value.NewNone(), fmt.Errorf("Database.Open() failed: %w", err)
	}
	if !isMemoryDatabase(args[0].Str) {
		var journalMode string
		if err := db.QueryRow("PRAGMA journal_mode=WAL").Scan(&journalMode); err != nil {
			_ = db.Close()
			return value.NewNone(), fmt.Errorf("Database.Open() could not enable WAL: %w", err)
		}
		if !strings.EqualFold(journalMode, "wal") {
			_ = db.Close()
			return value.NewNone(), fmt.Errorf("Database.Open() could not enable WAL (SQLite selected %q)", journalMode)
		}
	}
	return value.Value{Type: value.ValDatabase, Obj: &DatabaseHandle{db: db}}, nil
}

func isMemoryDatabase(path string) bool {
	lowerPath := strings.ToLower(path)
	return path == ":memory:" || strings.HasPrefix(lowerPath, "file::memory:") ||
		strings.Contains(lowerPath, "?mode=memory") || strings.Contains(lowerPath, "&mode=memory")
}

func databaseClose(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValDatabase {
		return value.NewNone(), fmt.Errorf("Database.Close() requires (Database)")
	}
	handle, ok := args[0].Obj.(*DatabaseHandle)
	if !ok || handle == nil || handle.db == nil {
		return value.NewNone(), fmt.Errorf("Database.Close() received a malformed Database")
	}
	handle.mu.Lock()
	defer handle.mu.Unlock()
	if handle.closed {
		return value.NewNone(), fmt.Errorf("Database.Close() database is already closed")
	}
	handle.closed = true
	if err := handle.db.Close(); err != nil {
		return value.NewNone(), fmt.Errorf("Database.Close() failed: %w", err)
	}
	return value.NewNone(), nil
}

func databaseBeginTx(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValDatabase {
		return value.NewNone(), fmt.Errorf("Database.BeginTx() requires (Database)")
	}
	handle, err := openDatabaseHandle(args[0])
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.BeginTx(): %w", err)
	}
	tx, err := handle.db.Begin()
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.BeginTx() failed: %w", err)
	}
	return value.Value{Type: value.ValTransaction, Obj: &TransactionHandle{tx: tx}}, nil
}

func databaseCommit(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValTransaction {
		return value.NewNone(), fmt.Errorf("Database.Commit() requires (Transaction)")
	}
	handle, err := openTransactionHandle(args[0])
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Commit(): %w", err)
	}
	handle.mu.Lock()
	defer handle.mu.Unlock()
	if handle.closed {
		return value.NewNone(), fmt.Errorf("Database.Commit() transaction is already closed")
	}
	handle.closed = true
	if err := handle.tx.Commit(); err != nil {
		return value.NewNone(), fmt.Errorf("Database.Commit() failed: %w", err)
	}
	return value.NewNone(), nil
}

func databaseRollback(args []value.Value) (value.Value, error) {
	if len(args) != 1 || args[0].Type != value.ValTransaction {
		return value.NewNone(), fmt.Errorf("Database.Rollback() requires (Transaction)")
	}
	handle, err := openTransactionHandle(args[0])
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Rollback(): %w", err)
	}
	handle.mu.Lock()
	defer handle.mu.Unlock()
	if handle.closed {
		return value.NewNone(), fmt.Errorf("Database.Rollback() transaction is already closed")
	}
	handle.closed = true
	if err := handle.tx.Rollback(); err != nil {
		return value.NewNone(), fmt.Errorf("Database.Rollback() failed: %w", err)
	}
	return value.NewNone(), nil
}

func databaseExecute(args []value.Value) (value.Value, error) {
	if len(args) < 2 || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Database.Execute() requires (Database or Transaction, String SQL [, parameters...])")
	}
	executor, err := databaseExecutorFor(args[0])
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Execute(): %w", err)
	}
	params, err := databaseParameters(args[2:])
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Execute() %w", err)
	}
	result, err := executor.Exec(args[1].Str, params...)
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Execute() failed: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Execute() could not read rows affected: %w", err)
	}
	lastInsertID := value.NewNone()
	if id, err := result.LastInsertId(); err == nil {
		lastInsertID = value.NewNumeric(float64(id))
	}
	return value.Value{Type: value.ValStruct, Obj: map[string]value.Value{
		"RowsAffected": value.NewNumeric(float64(rowsAffected)),
		"LastInsertID": lastInsertID,
	}}, nil
}

func databaseQuery(args []value.Value) (value.Value, error) {
	if len(args) < 2 || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Database.Query() requires (Database or Transaction, String SQL [, parameters...])")
	}
	executor, err := databaseExecutorFor(args[0])
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Query(): %w", err)
	}
	params, err := databaseParameters(args[2:])
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Query() %w", err)
	}
	rows, err := executor.Query(args[1].Str, params...)
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Query() failed: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return value.NewNone(), fmt.Errorf("Database.Query() could not read columns: %w", err)
	}
	seen := make(map[string]bool, len(columns))
	for _, column := range columns {
		if seen[column] {
			return value.NewNone(), fmt.Errorf("Database.Query() returned duplicate column name %q", column)
		}
		seen[column] = true
	}

	result := make([]value.Value, 0)
	raw := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range raw {
		dest[i] = &raw[i]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return value.NewNone(), fmt.Errorf("Database.Query() could not read row: %w", err)
		}
		fields := make(map[string]value.Value, len(columns))
		for i, column := range columns {
			converted, err := databaseValue(raw[i])
			if err != nil {
				return value.NewNone(), fmt.Errorf("Database.Query() column %q: %w", column, err)
			}
			fields[column] = converted
		}
		result = append(result, value.Value{Type: value.ValStruct, Obj: fields})
	}
	if err := rows.Err(); err != nil {
		return value.NewNone(), fmt.Errorf("Database.Query() failed while reading rows: %w", err)
	}
	return value.Value{Type: value.ValList, Obj: result}, nil
}

func openDatabaseHandle(v value.Value) (*DatabaseHandle, error) {
	handle, ok := v.Obj.(*DatabaseHandle)
	if !ok || handle == nil || handle.db == nil {
		return nil, fmt.Errorf("received a malformed Database")
	}
	handle.mu.Lock()
	closed := handle.closed
	handle.mu.Unlock()
	if closed {
		return nil, fmt.Errorf("database is closed")
	}
	return handle, nil
}

func openTransactionHandle(v value.Value) (*TransactionHandle, error) {
	handle, ok := v.Obj.(*TransactionHandle)
	if !ok || handle == nil || handle.tx == nil {
		return nil, fmt.Errorf("received a malformed Transaction")
	}
	handle.mu.Lock()
	closed := handle.closed
	handle.mu.Unlock()
	if closed {
		return nil, fmt.Errorf("transaction is closed")
	}
	return handle, nil
}

func databaseExecutorFor(v value.Value) (databaseExecutor, error) {
	switch v.Type {
	case value.ValDatabase:
		handle, err := openDatabaseHandle(v)
		if err != nil {
			return nil, err
		}
		return handle.db, nil
	case value.ValTransaction:
		handle, err := openTransactionHandle(v)
		if err != nil {
			return nil, err
		}
		return handle.tx, nil
	default:
		return nil, fmt.Errorf("expected Database or Transaction, got %s", v.Type)
	}
}

func databaseParameters(args []value.Value) ([]any, error) {
	params := make([]any, len(args))
	for i, arg := range args {
		switch arg.Type {
		case value.ValNone:
			params[i] = nil
		case value.ValBoolean:
			params[i] = arg.Bool
		case value.ValNumeric:
			if math.IsNaN(arg.Num) || math.IsInf(arg.Num, 0) {
				return nil, fmt.Errorf("parameter %d must be a finite Numeric", i+1)
			}
			params[i] = arg.Num
		case value.ValString:
			params[i] = arg.Str
		default:
			return nil, fmt.Errorf("parameter %d has unsupported type %s", i+1, arg.Type)
		}
	}
	return params, nil
}

func databaseValue(raw any) (value.Value, error) {
	switch v := raw.(type) {
	case nil:
		return value.NewNone(), nil
	case bool:
		return value.NewBoolean(v), nil
	case int64:
		return value.NewNumeric(float64(v)), nil
	case int:
		return value.NewNumeric(float64(v)), nil
	case float64:
		return value.NewNumeric(v), nil
	case string:
		return value.NewString(v), nil
	case []byte:
		return value.NewNone(), fmt.Errorf("SQLite BLOB values are not supported")
	default:
		return value.NewNone(), fmt.Errorf("unsupported SQLite value type %T", raw)
	}
}
