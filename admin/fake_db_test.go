package admin

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"testing"
)

// ── result & rows ─────────────────────────────────────────────────────────────

type adminFakeResult struct{ affected int64 }

func (r adminFakeResult) LastInsertId() (int64, error) { return 0, nil }
func (r adminFakeResult) RowsAffected() (int64, error) { return r.affected, nil }

type adminFakeRows struct {
	columns []string
	rows    [][]driver.Value
	idx     int
}

func (r *adminFakeRows) Columns() []string { return r.columns }
func (r *adminFakeRows) Close() error      { return nil }
func (r *adminFakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

// ── behavior & driver ─────────────────────────────────────────────────────────

type adminFakeBehavior struct {
	execFn  func(query string, args []driver.NamedValue) (driver.Result, error)
	queryFn func(query string, args []driver.NamedValue) (driver.Rows, error)
}

type adminFakeDriver struct{ b *adminFakeBehavior }

func (d *adminFakeDriver) Open(_ string) (driver.Conn, error) {
	return &adminFakeConn{b: d.b}, nil
}

type adminFakeConn struct{ b *adminFakeBehavior }

func (c *adminFakeConn) Prepare(_ string) (driver.Stmt, error) { return nil, fmt.Errorf("not impl") }
func (c *adminFakeConn) Close() error                          { return nil }
func (c *adminFakeConn) Begin() (driver.Tx, error)             { return &adminFakeTx{}, nil }

func (c *adminFakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.b.execFn == nil {
		return adminFakeResult{affected: 1}, nil
	}
	return c.b.execFn(query, args)
}

func (c *adminFakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.b.queryFn == nil {
		return &adminFakeRows{columns: []string{"c"}}, nil
	}
	return c.b.queryFn(query, args)
}

type adminFakeTx struct{}

func (tx *adminFakeTx) Commit() error   { return nil }
func (tx *adminFakeTx) Rollback() error { return nil }

// ── factory ───────────────────────────────────────────────────────────────────

var adminDBSeq int

func newAdminFakeDB(t *testing.T, b *adminFakeBehavior) *sql.DB {
	t.Helper()
	adminDBSeq++
	name := fmt.Sprintf("admin_fakedb_%d", adminDBSeq)
	sql.Register(name, &adminFakeDriver{b: b})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatalf("open admin fake db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// ── row helpers ───────────────────────────────────────────────────────────────

func noRows(cols ...string) *adminFakeRows {
	if len(cols) == 0 {
		cols = []string{"c"}
	}
	return &adminFakeRows{columns: cols}
}

func oneRow(cols []string, vals []driver.Value) *adminFakeRows {
	return &adminFakeRows{columns: cols, rows: [][]driver.Value{vals}}
}
