package admin

import (
	"database/sql/driver"
	"fmt"
	"testing"
)

// ── ensurePaymentAdminViews ───────────────────────────────────────────────────

func TestEnsurePaymentAdminViewsSucceeds(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 0}, nil
		},
	})
	if err := ensurePaymentAdminViews(db); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestEnsurePaymentAdminViewsErrorOnFirstView(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("create view failed")
		},
	})
	if err := ensurePaymentAdminViews(db); err == nil {
		t.Fatal("expected error when CREATE VIEW fails")
	}
}

// ── ensureScholarshipHubMenus ─────────────────────────────────────────────────

func TestEnsureScholarshipHubMenusTableCheckError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return nil, fmt.Errorf("query failed")
		},
	})
	if err := ensureScholarshipHubMenus(db); err == nil {
		t.Fatal("expected error when table-check query fails")
	}
}

func TestEnsureScholarshipHubMenusTableNotExists(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"exists"}, []driver.Value{false}), nil
		},
	})
	if err := ensureScholarshipHubMenus(db); err != nil {
		t.Fatalf("expected nil when table doesn't exist, got %v", err)
	}
}

func TestEnsureScholarshipHubMenusCreatesNewMenus(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // funding_options table exists
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2: // parent 'Scholarship Hub Panel' not found
				return noRows("id"), nil
			case 3: // INSERT parent RETURNING id
				return oneRow([]string{"id"}, []driver.Value{int64(95)}), nil
			case 4: // child '/info/funding_options' not found
				return noRows("id"), nil
			case 5: // INSERT child RETURNING id
				return oneRow([]string{"id"}, []driver.Value{int64(96)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureScholarshipHubMenus(db); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestEnsureScholarshipHubMenusUpdatesExistingMenus(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2: // parent found
				return oneRow([]string{"id"}, []driver.Value{int64(95)}), nil
			case 3: // child found
				return oneRow([]string{"id"}, []driver.Value{int64(96)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureScholarshipHubMenus(db); err != nil {
		t.Fatalf("expected no error for existing menus, got %v", err)
	}
}

// ── ensureCRUDMenus ───────────────────────────────────────────────────────────

func TestEnsureCRUDMenusErrorOnDataManagementQuery(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return nil, fmt.Errorf("db error")
		},
	})
	if err := ensureCRUDMenus(db, []tableMeta{}); err == nil {
		t.Fatal("expected error when data management menu query fails")
	}
}

func TestEnsureCRUDMenusCreatesDataManagementMenu(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // SELECT data management menu -> not found
				return noRows("id"), nil
			case 2: // INSERT data management RETURNING id
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureCRUDMenus(db, []tableMeta{}); err != nil {
		t.Fatalf("expected no error for empty tables, got %v", err)
	}
}

func TestEnsureCRUDMenusExistingDataManagementMenu(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureCRUDMenus(db, []tableMeta{}); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestEnsureCRUDMenusCreatesTableMenus(t *testing.T) {
	// One non-payment-panel table -> data management + table menu created
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			case 2: // menu for /info/users -> not found
				return noRows("id"), nil
			case 3: // INSERT menu RETURNING id
				return oneRow([]string{"id"}, []driver.Value{int64(101)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	tables := []tableMeta{{Name: "users", Primary: columnMeta{Name: "user_id"}, Columns: []columnMeta{{Name: "user_id"}}}}
	if err := ensureCRUDMenus(db, tables); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestEnsureCRUDMenusUpdatesExistingTableMenu(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			case 2: // menu for /info/users found
				return oneRow([]string{"id"}, []driver.Value{int64(200)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	tables := []tableMeta{{Name: "users", Primary: columnMeta{Name: "user_id"}, Columns: []columnMeta{{Name: "user_id"}}}}
	if err := ensureCRUDMenus(db, tables); err != nil {
		t.Fatalf("expected no error for existing table menu, got %v", err)
	}
}

func TestEnsureCRUDMenusSkipsPaymentPanelTables(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	tables := []tableMeta{{Name: "payments"}} // payment panel table -> skipped
	if err := ensureCRUDMenus(db, tables); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

// ── ensureCRUDMenus error paths ───────────────────────────────────────────────

func TestEnsureCRUDMenusCreateDataManagementMenuFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management menu not found
				return noRows("id"), nil
			default: // INSERT RETURNING id -> fails
				return nil, fmt.Errorf("insert data management failed")
			}
		},
	})
	if err := ensureCRUDMenus(db, []tableMeta{}); err == nil {
		t.Fatal("expected error when data management menu INSERT fails")
	}
}

func TestEnsureCRUDMenusTableMenuQueryFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			default: // SELECT table menu -> fails with non-ErrNoRows
				return nil, fmt.Errorf("db error on table menu query")
			}
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	tables := []tableMeta{{Name: "users", Primary: columnMeta{Name: "user_id"}, Columns: []columnMeta{{Name: "user_id"}}}}
	if err := ensureCRUDMenus(db, tables); err == nil {
		t.Fatal("expected error when table menu SELECT fails with db error")
	}
}

func TestEnsureCRUDMenusCreateTableMenuFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			case 2: // table menu not found
				return noRows("id"), nil
			default: // INSERT table menu RETURNING id -> fails
				return nil, fmt.Errorf("insert table menu failed")
			}
		},
	})
	tables := []tableMeta{{Name: "users", Primary: columnMeta{Name: "user_id"}, Columns: []columnMeta{{Name: "user_id"}}}}
	if err := ensureCRUDMenus(db, tables); err == nil {
		t.Fatal("expected error when table menu INSERT fails")
	}
}

func TestEnsureCRUDMenusUpdateTableMenuFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			case 2: // table menu found (triggers UPDATE path)
				return oneRow([]string{"id"}, []driver.Value{int64(200)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("update menu failed")
		},
	})
	tables := []tableMeta{{Name: "users", Primary: columnMeta{Name: "user_id"}, Columns: []columnMeta{{Name: "user_id"}}}}
	if err := ensureCRUDMenus(db, tables); err == nil {
		t.Fatal("expected error when table menu UPDATE fails")
	}
}

func TestEnsureCRUDMenusAssignTableMenuPermissionFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			case 2: // table menu not found
				return noRows("id"), nil
			case 3: // INSERT table menu RETURNING id
				return oneRow([]string{"id"}, []driver.Value{int64(101)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			return nil, fmt.Errorf("assign permission failed")
		},
	})
	tables := []tableMeta{{Name: "users", Primary: columnMeta{Name: "user_id"}, Columns: []columnMeta{{Name: "user_id"}}}}
	if err := ensureCRUDMenus(db, tables); err == nil {
		t.Fatal("expected error when role_menu INSERT for table menu fails")
	}
}

func TestEnsureCRUDMenusAssignDataManagementPermissionFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // data management found
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			return nil, fmt.Errorf("assign data management permission failed")
		},
	})
	// No tables -> skips table loop, goes straight to data management permission
	if err := ensureCRUDMenus(db, []tableMeta{}); err == nil {
		t.Fatal("expected error when role_menu INSERT for data management fails")
	}
}

// ── ensurePaymentAdminMenus ───────────────────────────────────────────────────

func TestEnsurePaymentAdminMenusErrorOnFirstQuery(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return nil, fmt.Errorf("db error")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when first query fails")
	}
}

func TestEnsurePaymentAdminMenusCleanSlateSuccess(t *testing.T) {
	// All menus are new — the function inserts everything from scratch.
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' parent -> not found
				return noRows("id"), nil
			case 2: // 'Payment Admin' legacy -> not found
				return noRows("id"), nil
			case 3: // INSERT 'Payment Panel' RETURNING id
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4: // SELECT parent_id=0 title='Payment Panel' (dup check)
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 5: // SELECT children WHERE parent_id=90
				return noRows("id", "uri"), nil
			// 4 items × 3 queries: dup check, existing menu check, INSERT
			case 6, 9, 12, 15: // dup rows -> no duplicates
				return noRows("id"), nil
			case 7, 10, 13, 16: // existing menu check -> not found
				return noRows("id"), nil
			case 8: // INSERT item 1
				return oneRow([]string{"id"}, []driver.Value{int64(101)}), nil
			case 11: // INSERT item 2
				return oneRow([]string{"id"}, []driver.Value{int64(102)}), nil
			case 14: // INSERT item 3
				return oneRow([]string{"id"}, []driver.Value{int64(103)}), nil
			case 17: // INSERT item 4
				return oneRow([]string{"id"}, []driver.Value{int64(104)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err != nil {
		t.Fatalf("expected no error for clean slate, got %v", err)
	}
}

func TestEnsurePaymentAdminMenusExistingMenusSuccess(t *testing.T) {
	// Parent and all child menus already exist -> function updates them.
	// Query sequence after the initial 4:
	//   5=item1-dup, 6=item1-existing, 7=item2-dup, 8=item2-existing, …
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' -> found
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2: // legacy 'Payment Admin' -> not found
				return noRows("id"), nil
			case 3: // dup-parent check
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4: // SELECT children WHERE parent_id=90 -> no stale children
				return noRows("id", "uri"), nil
			case 5, 7, 9, 11: // dup rows for items 1–4 -> no duplicates
				return noRows("id"), nil
			case 6: // existing menu for item 1 -> found
				return oneRow([]string{"id"}, []driver.Value{int64(201)}), nil
			case 8: // existing menu for item 2 -> found
				return oneRow([]string{"id"}, []driver.Value{int64(202)}), nil
			case 10: // existing menu for item 3 -> found
				return oneRow([]string{"id"}, []driver.Value{int64(203)}), nil
			case 12: // existing menu for item 4 -> found
				return oneRow([]string{"id"}, []driver.Value{int64(204)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err != nil {
		t.Fatalf("expected no error for existing menus, got %v", err)
	}
}

func TestEnsurePaymentAdminMenusSecondQueryFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' -> not found
				return noRows("id"), nil
			default:
				return nil, fmt.Errorf("second query failed")
			}
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when second query (legacy Payment Admin) fails")
	}
}

func TestEnsurePaymentAdminMenusRenameLegacyFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' not found (parentID=0)
				return noRows("id"), nil
			case 2: // 'Payment Admin' legacy found
				return oneRow([]string{"id"}, []driver.Value{int64(10)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("rename failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when renaming legacy Payment Admin menu fails")
	}
}

func TestEnsurePaymentAdminMenusCreateParentFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' not found
				return noRows("id"), nil
			case 2: // legacy 'Payment Admin' not found
				return noRows("id"), nil
			default: // INSERT parent RETURNING id -> fails
				return nil, fmt.Errorf("create parent failed")
			}
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when creating Payment Panel parent menu fails")
	}
}

func TestEnsurePaymentAdminMenusDupParentQueryFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' found
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2: // legacy not found
				return noRows("id"), nil
			default: // dup-parent SELECT fails
				return nil, fmt.Errorf("dup parent query failed")
			}
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when duplicate parent query fails")
	}
}

func TestEnsurePaymentAdminMenusChildrenQueryFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' found
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2: // legacy not found
				return noRows("id"), nil
			case 3: // dup-parent -> only parent itself
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			default: // children query fails
				return nil, fmt.Errorf("children query failed")
			}
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when children query fails")
	}
}

func TestEnsurePaymentAdminMenusNormalizeURIFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' found
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2: // legacy not found
				return noRows("id"), nil
			case 3: // dup-parent -> only self
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4: // children query -> no stale children
				return noRows("id", "uri"), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("normalize uri failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when normalizing legacy payment status URI fails")
	}
}

func TestEnsurePaymentAdminMenusDeleteStaleChildRoleFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4: // children query -> one stale child
				return &adminFakeRows{
					columns: []string{"id", "uri"},
					rows:    [][]driver.Value{{int64(999), "/old/stale"}},
				}, nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount == 1 {
				// normalize URI succeeds
				return adminFakeResult{affected: 0}, nil
			}
			// delete stale child role mapping fails
			return nil, fmt.Errorf("delete stale child role failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when deleting stale child role mapping fails")
	}
}

func TestEnsurePaymentAdminMenusDupItemQueryFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			default: // first dup-item query fails
				return nil, fmt.Errorf("dup item query failed")
			}
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			return adminFakeResult{affected: 0}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when dup item query fails")
	}
}

func TestEnsurePaymentAdminMenusFindItemFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5: // dup rows for first item -> no dups
				return noRows("id"), nil
			default: // SELECT id FROM goadmin_menu WHERE uri = $1 -> fails
				return nil, fmt.Errorf("find item failed")
			}
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			return adminFakeResult{affected: 0}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when finding existing payment menu item fails")
	}
}

func TestEnsurePaymentAdminMenusCreateItemFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5: // dup rows -> no dups
				return noRows("id"), nil
			case 6: // existing item -> not found (triggers INSERT)
				return noRows("id"), nil
			default: // INSERT RETURNING id -> fails
				return nil, fmt.Errorf("create item failed")
			}
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			return adminFakeResult{affected: 0}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when creating payment menu item fails")
	}
}

func TestEnsurePaymentAdminMenusUpdateItemFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5: // dup rows -> no dups
				return noRows("id"), nil
			case 6: // existing item found (triggers UPDATE)
				return oneRow([]string{"id"}, []driver.Value{int64(201)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			return nil, fmt.Errorf("update item failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when updating existing payment menu item fails")
	}
}

func TestEnsurePaymentAdminMenusAssignItemPermissionFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5: // dup rows -> no dups
				return noRows("id"), nil
			case 6: // existing item -> not found (INSERT path)
				return noRows("id"), nil
			case 7: // INSERT RETURNING id -> success
				return oneRow([]string{"id"}, []driver.Value{int64(101)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			// exec 1 = normalize URI (succeeds), exec 2 = assign permission -> fails
			if execCount == 1 {
				return adminFakeResult{affected: 0}, nil
			}
			return nil, fmt.Errorf("assign permission failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when assigning payment item permission fails")
	}
}

func TestEnsurePaymentAdminMenusAssignParentPermissionFails(t *testing.T) {
	// All 4 items succeed; the final parent permission assignment fails.
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' found
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2: // legacy not found
				return noRows("id"), nil
			case 3: // dup-parent -> only self
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4: // children -> none
				return noRows("id", "uri"), nil
			// Items 1–4: dup-check then existing-check for each (no dups, not found -> INSERT)
			case 5, 7, 9, 11:
				return noRows("id"), nil
			case 6:
				return oneRow([]string{"id"}, []driver.Value{int64(101)}), nil
			case 8:
				return oneRow([]string{"id"}, []driver.Value{int64(102)}), nil
			case 10:
				return oneRow([]string{"id"}, []driver.Value{int64(103)}), nil
			case 12:
				return oneRow([]string{"id"}, []driver.Value{int64(104)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			// exec 1 = normalize URI succeeds
			// exec 2..5 = item permissions succeed
			// exec 6 = parent permission fails
			if execCount <= 5 {
				return adminFakeResult{affected: 1}, nil
			}
			return nil, fmt.Errorf("assign parent permission failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when assigning payment parent permission fails")
	}
}

func TestEnsurePaymentAdminMenusMergeIntoErrors(t *testing.T) {
	// Trigger mergeMenuInto error paths by having a duplicate parent.
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // 'Payment Panel' found (parentID=90)
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2: // legacy not found
				return noRows("id"), nil
			case 3: // dup-parent query -> returns two IDs (90 and 91)
				return &adminFakeRows{
					columns: []string{"id"},
					rows:    [][]driver.Value{{int64(91)}, {int64(90)}},
				}, nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("merge exec failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when mergeMenuInto exec fails during dedup")
	}
}

func TestEnsurePaymentAdminMenusLegacyRenameSuccessPath(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return noRows("id"), nil
			case 2:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5, 7, 9, 11:
				return noRows("id"), nil
			case 6:
				return oneRow([]string{"id"}, []driver.Value{int64(201)}), nil
			case 8:
				return oneRow([]string{"id"}, []driver.Value{int64(202)}), nil
			case 10:
				return oneRow([]string{"id"}, []driver.Value{int64(203)}), nil
			case 12:
				return oneRow([]string{"id"}, []driver.Value{int64(204)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err != nil {
		t.Fatalf("expected no error on legacy rename success path, got %v", err)
	}
}

func TestEnsurePaymentAdminMenusMergeLegacyParentSuccessPath(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return oneRow([]string{"id"}, []driver.Value{int64(91)}), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5, 7, 9, 11:
				return noRows("id"), nil
			case 6:
				return oneRow([]string{"id"}, []driver.Value{int64(301)}), nil
			case 8:
				return oneRow([]string{"id"}, []driver.Value{int64(302)}), nil
			case 10:
				return oneRow([]string{"id"}, []driver.Value{int64(303)}), nil
			case 12:
				return oneRow([]string{"id"}, []driver.Value{int64(304)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err != nil {
		t.Fatalf("expected no error when merging legacy parent succeeds, got %v", err)
	}
}

func TestEnsurePaymentAdminMenusDuplicateItemSameIDNoOpMerge(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5:
				return &adminFakeRows{
					columns: []string{"id"},
					rows:    [][]driver.Value{{int64(201)}, {int64(201)}},
				}, nil
			case 6:
				return oneRow([]string{"id"}, []driver.Value{int64(201)}), nil
			case 7, 9, 11:
				return noRows("id"), nil
			case 8:
				return oneRow([]string{"id"}, []driver.Value{int64(202)}), nil
			case 10:
				return oneRow([]string{"id"}, []driver.Value{int64(203)}), nil
			case 12:
				return oneRow([]string{"id"}, []driver.Value{int64(204)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err != nil {
		t.Fatalf("expected no error when duplicate item ids collapse to same keep id, got %v", err)
	}
}

func TestEnsurePaymentAdminMenusDuplicateParentScanFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			default:
				return &adminFakeRows{
					columns: []string{"id", "extra"},
					rows:    [][]driver.Value{{int64(90), "x"}},
				}, nil
			}
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when duplicate parent scan fails")
	}
}

func TestEnsurePaymentAdminMenusDuplicateParentIterErr(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			default:
				return &adminIterErrRows{
					columns: []string{"id"},
					err:     fmt.Errorf("parent iteration failed"),
				}, nil
			}
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when duplicate parent row iteration fails")
	}
}

func TestEnsurePaymentAdminMenusChildScanFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			default:
				return &adminFakeRows{
					columns: []string{"id", "uri", "extra"},
					rows:    [][]driver.Value{{int64(9), "/old/stale", "x"}},
				}, nil
			}
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when payment child scan fails")
	}
}

func TestEnsurePaymentAdminMenusChildIterErr(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			default:
				return &adminIterErrRows{
					columns: []string{"id", "uri"},
					err:     fmt.Errorf("child iteration failed"),
				}, nil
			}
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when payment child iteration fails")
	}
}

func TestEnsurePaymentAdminMenusDeleteStaleChildMenuFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return &adminFakeRows{
					columns: []string{"id", "uri"},
					rows:    [][]driver.Value{{int64(999), "/old/stale"}},
				}, nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount <= 2 {
				return adminFakeResult{affected: 1}, nil
			}
			return nil, fmt.Errorf("delete stale child menu failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when deleting stale child menu fails")
	}
}

func TestEnsurePaymentAdminMenusDuplicateItemScanFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			default:
				return &adminFakeRows{
					columns: []string{"id", "extra"},
					rows:    [][]driver.Value{{int64(101), "x"}},
				}, nil
			}
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when duplicate item scan fails")
	}
}

func TestEnsurePaymentAdminMenusDuplicateItemIterErr(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			default:
				return &adminIterErrRows{
					columns: []string{"id"},
					err:     fmt.Errorf("duplicate item iteration failed"),
				}, nil
			}
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when duplicate item iteration fails")
	}
}

func TestEnsurePaymentAdminMenusDuplicateItemMergeFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5:
				return &adminFakeRows{
					columns: []string{"id"},
					rows:    [][]driver.Value{{int64(101)}, {int64(102)}},
				}, nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount == 1 {
				return adminFakeResult{affected: 1}, nil
			}
			return nil, fmt.Errorf("merge duplicate item failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when duplicate item merge fails")
	}
}

func TestEnsurePaymentAdminMenusMergeLegacyRoleMappingStepFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return oneRow([]string{"id"}, []driver.Value{int64(91)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount == 1 {
				return adminFakeResult{affected: 1}, nil
			}
			return nil, fmt.Errorf("move role mapping failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when merge legacy role mapping step fails")
	}
}

func TestEnsurePaymentAdminMenusMergeLegacyCleanupRoleMappingFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return oneRow([]string{"id"}, []driver.Value{int64(91)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount <= 2 {
				return adminFakeResult{affected: 1}, nil
			}
			return nil, fmt.Errorf("cleanup role mapping failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when merge legacy cleanup role mapping step fails")
	}
}

func TestEnsurePaymentAdminMenusMergeLegacyDeleteDuplicateMenuFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return oneRow([]string{"id"}, []driver.Value{int64(91)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount <= 3 {
				return adminFakeResult{affected: 1}, nil
			}
			return nil, fmt.Errorf("delete duplicate menu failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when merge legacy delete duplicate menu step fails")
	}
}

func TestEnsurePaymentAdminMenusMergeLegacyWrapperError(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return oneRow([]string{"id"}, []driver.Value{int64(91)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("merge failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected merge legacy payment admin menu wrapper error")
	}
}

func TestEnsurePaymentAdminMenusFinalParentPermissionFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 2:
				return noRows("id"), nil
			case 3:
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case 4:
				return noRows("id", "uri"), nil
			case 5, 7, 9, 11:
				return noRows("id"), nil
			case 6:
				return oneRow([]string{"id"}, []driver.Value{int64(501)}), nil
			case 8:
				return oneRow([]string{"id"}, []driver.Value{int64(502)}), nil
			case 10:
				return oneRow([]string{"id"}, []driver.Value{int64(503)}), nil
			case 12:
				return oneRow([]string{"id"}, []driver.Value{int64(504)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount <= 9 {
				return adminFakeResult{affected: 1}, nil
			}
			return nil, fmt.Errorf("assign final parent permission failed")
		},
	})
	if err := ensurePaymentAdminMenus(db); err == nil {
		t.Fatal("expected error when assigning final parent menu permission fails")
	}
}

// ── ensureScholarshipHubMenus error paths ─────────────────────────────────────

func TestEnsureScholarshipHubMenusFindParentFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // funding_options exists
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			default: // find parent -> fails (non-ErrNoRows)
				return nil, fmt.Errorf("find parent failed")
			}
		},
	})
	if err := ensureScholarshipHubMenus(db); err == nil {
		t.Fatal("expected error when finding parent menu fails")
	}
}

func TestEnsureScholarshipHubMenusCreateParentFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2: // parent not found
				return noRows("id"), nil
			default: // INSERT parent RETURNING id -> fails
				return nil, fmt.Errorf("create parent failed")
			}
		},
	})
	if err := ensureScholarshipHubMenus(db); err == nil {
		t.Fatal("expected error when creating Scholarship Hub parent menu fails")
	}
}

func TestEnsureScholarshipHubMenusFindChildFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2: // parent found
				return oneRow([]string{"id"}, []driver.Value{int64(95)}), nil
			default: // find child -> fails (non-ErrNoRows)
				return nil, fmt.Errorf("find child failed")
			}
		},
	})
	if err := ensureScholarshipHubMenus(db); err == nil {
		t.Fatal("expected error when finding child menu fails")
	}
}

func TestEnsureScholarshipHubMenusCreateChildFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2: // parent found
				return oneRow([]string{"id"}, []driver.Value{int64(95)}), nil
			case 3: // child not found
				return noRows("id"), nil
			default: // INSERT child RETURNING id -> fails
				return nil, fmt.Errorf("create child failed")
			}
		},
	})
	if err := ensureScholarshipHubMenus(db); err == nil {
		t.Fatal("expected error when creating Scholarship Hub child menu fails")
	}
}

func TestEnsureScholarshipHubMenusUpdateChildFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2: // parent found
				return oneRow([]string{"id"}, []driver.Value{int64(95)}), nil
			case 3: // child found (triggers UPDATE path)
				return oneRow([]string{"id"}, []driver.Value{int64(96)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("update child failed")
		},
	})
	if err := ensureScholarshipHubMenus(db); err == nil {
		t.Fatal("expected error when updating Scholarship Hub child menu fails")
	}
}

func TestEnsureScholarshipHubMenusAssignPermissionFails(t *testing.T) {
	queryCount := 0
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2: // parent found
				return oneRow([]string{"id"}, []driver.Value{int64(95)}), nil
			case 3: // child found -> UPDATE path
				return oneRow([]string{"id"}, []driver.Value{int64(96)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount == 1 {
				return adminFakeResult{affected: 1}, nil // UPDATE child succeeds
			}
			return nil, fmt.Errorf("assign permission failed")
		},
	})
	if err := ensureScholarshipHubMenus(db); err == nil {
		t.Fatal("expected error when assigning Scholarship Hub menu permission fails")
	}
}
