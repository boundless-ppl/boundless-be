package admin

import (
	"database/sql/driver"
	"fmt"
	"testing"
)

// ── deletePendingPaymentsByIDs — ExecContext error path ───────────────────────

func TestDeletePendingPaymentsByIDsExecError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("delete failed")
		},
	})
	paymentID := "11111111-1111-1111-1111-111111111111"
	if err := deletePendingPaymentsByIDs(db, []string{paymentID}); err == nil {
		t.Fatal("expected error when ExecContext fails")
	}
}

func TestDeletePendingPaymentsByIDsSuccessWithValidUUID(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	paymentID := "22222222-2222-2222-2222-222222222222"
	if err := deletePendingPaymentsByIDs(db, []string{paymentID}); err != nil {
		t.Fatalf("expected no error for valid UUID, got %v", err)
	}
}

func TestDeletePendingPaymentsByIDsSuccessMultipleIDs(t *testing.T) {
	execCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			execCount++
			return adminFakeResult{affected: 1}, nil
		},
	})
	ids := []string{
		"11111111-1111-1111-1111-111111111111",
		"22222222-2222-2222-2222-222222222222",
		"33333333-3333-3333-3333-333333333333",
	}
	if err := deletePendingPaymentsByIDs(db, ids); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if execCount != 3 {
		t.Fatalf("expected 3 exec calls, got %d", execCount)
	}
}
