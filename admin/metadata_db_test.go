package admin

import (
	"context"
	"database/sql/driver"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	goadminctx "github.com/GoAdminGroup/go-admin/context"
)

// ── discoverTables ────────────────────────────────────────────────────────────

func TestDiscoverTablesQueryError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return nil, fmt.Errorf("query tables failed")
		},
	})
	_, err := discoverTables(db)
	if err == nil {
		t.Fatal("expected error when table query fails")
	}
}

func TestDiscoverTablesNoTablesReturnsEmpty(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return noRows("table_name"), nil
		},
	})
	tables, err := discoverTables(db)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(tables) != 0 {
		t.Fatalf("expected 0 tables, got %d", len(tables))
	}
}

func TestDiscoverTablesSuccessOneTable(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // SELECT table_name FROM information_schema.tables
				return oneRow([]string{"table_name"}, []driver.Value{"test_table"}), nil
			case 2: // SELECT columns for test_table
				return oneRow(
					[]string{"column_name", "data_type", "udt_name", "is_nullable", "is_primary"},
					[]driver.Value{"id", "integer", "int4", false, true},
				), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
	})
	tables, err := discoverTables(db)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("expected 1 table, got %d", len(tables))
	}
	if tables[0].Name != "test_table" {
		t.Fatalf("expected 'test_table', got %q", tables[0].Name)
	}
	if tables[0].Primary.Name != "id" {
		t.Fatalf("expected primary key 'id', got %q", tables[0].Primary.Name)
	}
}

func TestDiscoverTablesColumnQueryError(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"table_name"}, []driver.Value{"test_table"}), nil
			case 2: // column query fails
				return nil, fmt.Errorf("column query failed")
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
	})
	_, err := discoverTables(db)
	if err == nil {
		t.Fatal("expected error when column query fails")
	}
}

func TestDiscoverTablesNoColumnsError(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"table_name"}, []driver.Value{"empty_table"}), nil
			case 2: // no columns
				return noRows("column_name", "data_type", "udt_name", "is_nullable", "is_primary"), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
	})
	_, err := discoverTables(db)
	if err == nil {
		t.Fatal("expected error for table with no columns")
	}
}

// ── discoverColumns ───────────────────────────────────────────────────────────

func TestDiscoverColumnsSuccess(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return &adminFakeRows{
				columns: []string{"column_name", "data_type", "udt_name", "is_nullable", "is_primary"},
				rows: [][]driver.Value{
					{"id", "uuid", "uuid", false, true},
					{"name", "character varying", "varchar", true, false},
				},
			}, nil
		},
	})
	meta, err := discoverColumns(context.Background(), db, "test_table")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if meta.Name != "test_table" {
		t.Fatalf("expected name 'test_table', got %q", meta.Name)
	}
	if len(meta.Columns) != 2 {
		t.Fatalf("expected 2 columns, got %d", len(meta.Columns))
	}
	if meta.Primary.Name != "id" {
		t.Fatalf("expected primary key 'id', got %q", meta.Primary.Name)
	}
}

func TestDiscoverColumnsNoPrimaryKeyUsesFirstColumn(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow(
				[]string{"column_name", "data_type", "udt_name", "is_nullable", "is_primary"},
				[]driver.Value{"email", "text", "text", false, false},
			), nil
		},
	})
	meta, err := discoverColumns(context.Background(), db, "test_table")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if meta.Primary.Name != "email" {
		t.Fatalf("expected first column 'email' as fallback primary, got %q", meta.Primary.Name)
	}
}

// ── AvailableTableNames ───────────────────────────────────────────────────────

func TestAvailableTableNamesSuccess(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return &adminFakeRows{
					columns: []string{"table_name"},
					rows:    [][]driver.Value{{"beta_table"}, {"alpha_table"}},
				}, nil
			case 2: // columns for beta_table
				return oneRow(
					[]string{"column_name", "data_type", "udt_name", "is_nullable", "is_primary"},
					[]driver.Value{"id", "integer", "int4", false, true},
				), nil
			case 3: // columns for alpha_table
				return oneRow(
					[]string{"column_name", "data_type", "udt_name", "is_nullable", "is_primary"},
					[]driver.Value{"id", "integer", "int4", false, true},
				), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
	})
	names, err := AvailableTableNames(db)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("expected 2 names, got %d", len(names))
	}
	// AvailableTableNames sorts the result
	if names[0] != "alpha_table" || names[1] != "beta_table" {
		t.Fatalf("expected sorted [alpha_table, beta_table], got %v", names)
	}
}

func TestAvailableTableNamesError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return nil, fmt.Errorf("discover tables failed")
		},
	})
	_, err := AvailableTableNames(db)
	if err == nil {
		t.Fatal("expected error when discoverTables fails")
	}
}

// ── discoverTables extra error paths ─────────────────────────────────────────

// adminIterErrRows is a driver.Rows that immediately returns an error from Next,
// causing rows.Next() to return false and rows.Err() to carry the error.
type adminIterErrRows struct {
	columns []string
	err     error
}

func (r *adminIterErrRows) Columns() []string           { return r.columns }
func (r *adminIterErrRows) Close() error                { return nil }
func (r *adminIterErrRows) Next(_ []driver.Value) error { return r.err }

func TestDiscoverTablesIterError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return &adminIterErrRows{
				columns: []string{"table_name"},
				err:     fmt.Errorf("iteration error"),
			}, nil
		},
	})
	_, err := discoverTables(db)
	if err == nil {
		t.Fatal("expected error when rows iteration fails in discoverTables")
	}
}

func TestDiscoverTablesScanError(t *testing.T) {
	// Returning 2 columns while Scan expects 1 triggers a column-count mismatch error.
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return &adminFakeRows{
				columns: []string{"table_name", "extra_col"},
				rows:    [][]driver.Value{{"test_table", "extra"}},
			}, nil
		},
	})
	_, err := discoverTables(db)
	if err == nil {
		t.Fatal("expected error when table name scan fails due to column count mismatch")
	}
}

// ── discoverColumns extra error paths ────────────────────────────────────────

func TestDiscoverColumnsIterError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return &adminIterErrRows{
				columns: []string{"column_name", "data_type", "udt_name", "is_nullable", "is_primary"},
				err:     fmt.Errorf("column iteration error"),
			}, nil
		},
	})
	_, err := discoverColumns(context.Background(), db, "test_table")
	if err == nil {
		t.Fatal("expected error when column rows iteration fails")
	}
}

func TestDiscoverColumnsScanError(t *testing.T) {
	// "not-a-bool" cannot be converted to bool → scan fails.
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow(
				[]string{"column_name", "data_type", "udt_name", "is_nullable", "is_primary"},
				[]driver.Value{"id", "integer", "int4", "not-a-bool", "not-a-bool"},
			), nil
		},
	})
	_, err := discoverColumns(context.Background(), db, "test_table")
	if err == nil {
		t.Fatal("expected error when bool column scan fails")
	}
}

// ── AdminURL url.Parse error path ────────────────────────────────────────────

func TestAdminURLUrlParseError(t *testing.T) {
	// "http://[" has an unclosed IPv6 bracket — url.Parse returns an error.
	got := AdminURL("http://[")
	if !strings.HasSuffix(got, "/"+urlPrefix) {
		t.Fatalf("expected fallback URL ending with /%s, got %q", urlPrefix, got)
	}
}

// ── buildTable ────────────────────────────────────────────────────────────────

func TestBuildTableReturnsNonNil(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	ctx := goadminctx.NewContext(req)
	meta := tableMeta{
		Name:    "users",
		Primary: columnMeta{Name: "user_id", DataType: "uuid"},
		Columns: []columnMeta{
			{Name: "user_id", DataType: "uuid", IsPrimary: true},
			{Name: "email", DataType: "character varying"},
		},
	}
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	tb := buildTable(ctx, meta, db)
	if tb == nil {
		t.Fatal("expected non-nil table from buildTable")
	}
}

func TestBuildTableWithSubscriptionsCustomizer(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	ctx := goadminctx.NewContext(req)
	meta := tableMeta{
		Name:    "subscriptions",
		Primary: columnMeta{Name: "id", DataType: "bigint"},
		Columns: []columnMeta{{Name: "id", DataType: "bigint", IsPrimary: true}},
	}
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	tb := buildTable(ctx, meta, db)
	if tb == nil {
		t.Fatal("expected non-nil table for subscriptions")
	}
}

func TestBuildTableWithPaymentSubscribersViewCustomizer(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	ctx := goadminctx.NewContext(req)
	meta := tableMeta{
		Name:    "admin_payment_subscribers_v",
		Primary: columnMeta{Name: "user_id", DataType: "uuid"},
		Columns: []columnMeta{{Name: "user_id", DataType: "uuid", IsPrimary: true}},
	}
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	tb := buildTable(ctx, meta, db)
	if tb == nil {
		t.Fatal("expected non-nil table for admin_payment_subscribers_v")
	}
}

func TestBuildTableWithPaymentRequestsViewCustomizer(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	ctx := goadminctx.NewContext(req)
	meta := tableMeta{
		Name:    "admin_payment_requests_v",
		Primary: columnMeta{Name: "payment_id", DataType: "uuid"},
		Columns: []columnMeta{{Name: "payment_id", DataType: "uuid", IsPrimary: true}},
	}
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	tb := buildTable(ctx, meta, db)
	if tb == nil {
		t.Fatal("expected non-nil table for admin_payment_requests_v")
	}
}

func TestBuildTableSubscriptionsDeleteFnReturnsDisabledError(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	ctx := goadminctx.NewContext(req)
	meta := tableMeta{
		Name:    "subscriptions",
		Primary: columnMeta{Name: "id", DataType: "bigint"},
		Columns: []columnMeta{{Name: "id", DataType: "bigint", IsPrimary: true}},
	}
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	tb := buildTable(ctx, meta, db)
	if tb == nil {
		t.Fatal("expected non-nil table for subscriptions")
	}
	if tb.GetInfo().DeleteFn == nil {
		t.Fatal("expected subscriptions customizer to set DeleteFn")
	}

	err := tb.GetInfo().DeleteFn([]string{"1"})
	if err == nil {
		t.Fatal("expected delete fn to reject subscriptions deletion")
	}
}

func TestBuildTablePaymentRequestsDeleteFnDelegatesToBusinessDelete(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	ctx := goadminctx.NewContext(req)
	meta := tableMeta{
		Name:    "admin_payment_requests_v",
		Primary: columnMeta{Name: "payment_id", DataType: "uuid"},
		Columns: []columnMeta{{Name: "payment_id", DataType: "uuid", IsPrimary: true}},
	}
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"status"}, []driver.Value{"pending"}), nil
			case 2:
				return oneRow([]string{"status"}, []driver.Value{"pending"}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			return adminFakeResult{affected: 1}, nil
		},
	})
	tb := buildTable(ctx, meta, db)
	if tb == nil {
		t.Fatal("expected non-nil table for admin_payment_requests_v")
	}
	if tb.GetInfo().DeleteFn == nil {
		t.Fatal("expected payment requests customizer to set DeleteFn")
	}

	if err := tb.GetInfo().DeleteFn([]string{
		"11111111-1111-1111-1111-111111111111",
		"22222222-2222-2222-2222-222222222222",
	}); err != nil {
		t.Fatalf("expected delete fn to succeed for pending payments, got %v", err)
	}
	if execCount == 0 {
		t.Fatal("expected delete fn to execute business deletion statements")
	}
}
