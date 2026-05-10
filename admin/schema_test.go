package admin

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"testing"
)

// ── ensureGoAdminSchema ───────────────────────────────────────────────────────

func TestEnsureGoAdminSchemaSucceeds(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 0}, nil
		},
	})
	if err := ensureGoAdminSchema(db); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestEnsureGoAdminSchemaErrorOnFirstStatement(t *testing.T) {
	callCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			callCount++
			if callCount == 1 {
				return nil, fmt.Errorf("create table failed")
			}
			return adminFakeResult{affected: 0}, nil
		},
	})
	if err := ensureGoAdminSchema(db); err == nil {
		t.Fatal("expected error on first statement failure")
	}
}

// ── ensureGoAdminSuperuser ────────────────────────────────────────────────────

func TestEnsureGoAdminSuperuserRejectsEmptyEmail(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	if err := ensureGoAdminSuperuser(db, "", "StrongPass123!"); err == nil {
		t.Fatal("expected error for empty email")
	}
}

func TestEnsureGoAdminSuperuserRejectsEmptyPassword(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	if err := ensureGoAdminSuperuser(db, "admin@test.com", "   "); err == nil {
		t.Fatal("expected error for blank password")
	}
}

func TestEnsureGoAdminSuperuserSucceeds(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"id"}, []driver.Value{int64(1)}), nil
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureGoAdminSuperuser(db, "admin@test.com", "StrongPass123!"); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestEnsureGoAdminSuperuserErrorOnInsert(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return nil, fmt.Errorf("insert failed")
		},
	})
	if err := ensureGoAdminSuperuser(db, "admin@test.com", "StrongPass123!"); err == nil {
		t.Fatal("expected error when INSERT fails")
	}
}

func TestEnsureGoAdminSuperuserErrorOnRoleAssign(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"id"}, []driver.Value{int64(1)}), nil
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("exec failed")
		},
	})
	if err := ensureGoAdminSuperuser(db, "admin@test.com", "StrongPass123!"); err == nil {
		t.Fatal("expected error when role exec fails")
	}
}

// ── ensureAppAdminUser ────────────────────────────────────────────────────────

func TestEnsureAppAdminUserRejectsEmptyEmail(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	if err := ensureAppAdminUser(db, "", "StrongPass123!", "Admin"); err == nil {
		t.Fatal("expected error for empty email")
	}
}

func TestEnsureAppAdminUserRejectsEmptyPassword(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	if err := ensureAppAdminUser(db, "admin@test.com", "", "Admin"); err == nil {
		t.Fatal("expected error for empty password")
	}
}

func TestEnsureAppAdminUserTableNotExists(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"exists"}, []driver.Value{false}), nil
		},
	})
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", "Admin"); err == nil {
		t.Fatal("expected error when users table does not exist")
	}
}

func TestEnsureAppAdminUserTableCheckError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return nil, fmt.Errorf("query failed")
		},
	})
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", "Admin"); err == nil {
		t.Fatal("expected error when table-check query fails")
	}
}

func TestEnsureAppAdminUserSucceedsNewUser(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2:
				return noRows("user_id", "role"), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", "Admin User"); err != nil {
		t.Fatalf("expected no error for new user, got %v", err)
	}
}

func TestEnsureAppAdminUserSucceedsExistingAdminUser(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2:
				return oneRow([]string{"user_id", "role"}, []driver.Value{"user-123", "admin"}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", "Admin User"); err != nil {
		t.Fatalf("expected no error for existing admin user, got %v", err)
	}
}

func TestEnsureAppAdminUserRejectsNonAdminRole(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2:
				return oneRow([]string{"user_id", "role"}, []driver.Value{"user-456", "user"}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
	})
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", "Admin"); err == nil {
		t.Fatal("expected error for non-admin role user")
	}
}

func TestEnsureGoAdminSuperuserCleanupRoleUsersFails(t *testing.T) {
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"id"}, []driver.Value{int64(1)}), nil
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount == 2 {
				return nil, fmt.Errorf("delete role users failed")
			}
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureGoAdminSuperuser(db, "admin@test.com", "StrongPass123!"); err == nil {
		t.Fatal("expected error when cleanup of legacy role users fails")
	}
}

func TestEnsureGoAdminSuperuserCleanupUserFails(t *testing.T) {
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"id"}, []driver.Value{int64(1)}), nil
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			if execCount == 3 {
				return nil, fmt.Errorf("delete admin user failed")
			}
			return adminFakeResult{affected: 1}, nil
		},
	})
	if err := ensureGoAdminSuperuser(db, "admin@test.com", "StrongPass123!"); err == nil {
		t.Fatal("expected error when cleanup of legacy admin user fails")
	}
}

func TestEnsureAppAdminUserFindUserQueryFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			default:
				return nil, fmt.Errorf("scan error, not ErrNoRows")
			}
		},
	})
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", "Admin"); err == nil {
		t.Fatal("expected error when find-user query fails with non-ErrNoRows")
	}
}

func TestEnsureAppAdminUserCreateUserExecFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2:
				return noRows("user_id", "role"), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("insert user failed")
		},
	})
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", "Admin"); err == nil {
		t.Fatal("expected error when INSERT INTO users fails")
	}
}

func TestEnsureAppAdminUserUpdatePasswordFails(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2:
				return oneRow([]string{"user_id", "role"}, []driver.Value{"user-123", "admin"}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("update password failed")
		},
	})
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", "Admin"); err == nil {
		t.Fatal("expected error when UPDATE users SET password_hash fails")
	}
}

func TestEnsureAppAdminUserUsesEmailAsNameWhenNameBlank(t *testing.T) {
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case 2:
				return noRows("user_id", "role"), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	// Empty name → function uses email as name; should still succeed.
	if err := ensureAppAdminUser(db, "admin@test.com", "StrongPass123!", ""); err != nil {
		t.Fatalf("expected no error when name is blank, got %v", err)
	}
}

// ── bcrypt failure paths ───────────────────────────────────────────────────────

func TestEnsureGoAdminSuperuserBcryptFails(t *testing.T) {
	// golang.org/x/crypto/bcrypt returns ErrPasswordTooLong for passwords > 72 bytes.
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	longPassword := strings.Repeat("x", 73)
	if err := ensureGoAdminSuperuser(db, "admin@test.com", longPassword); err == nil {
		t.Fatal("expected bcrypt error for password exceeding 72 bytes")
	}
}

func TestEnsureAppAdminUserBcryptFails(t *testing.T) {
	// bcrypt is called after the table-existence check; the check must pass first.
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"exists"}, []driver.Value{true}), nil
		},
	})
	longPassword := strings.Repeat("x", 73)
	if err := ensureAppAdminUser(db, "admin@test.com", longPassword, "Admin"); err == nil {
		t.Fatal("expected bcrypt error for password exceeding 72 bytes")
	}
}
