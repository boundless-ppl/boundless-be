package admin

import (
	"context"
	"database/sql/driver"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goadminctx "github.com/GoAdminGroup/go-admin/context"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// ── rawUserIDToInt64 ──────────────────────────────────────────────────────────

func TestRawUserIDToInt64Float64(t *testing.T) {
	id, ok := rawUserIDToInt64(float64(7))
	if !ok || id != 7 {
		t.Fatalf("expected (7, true), got (%d, %v)", id, ok)
	}
}

func TestRawUserIDToInt64Int64(t *testing.T) {
	id, ok := rawUserIDToInt64(int64(42))
	if !ok || id != 42 {
		t.Fatalf("expected (42, true), got (%d, %v)", id, ok)
	}
}

func TestRawUserIDToInt64Int(t *testing.T) {
	id, ok := rawUserIDToInt64(int(99))
	if !ok || id != 99 {
		t.Fatalf("expected (99, true), got (%d, %v)", id, ok)
	}
}

func TestRawUserIDToInt64DefaultReturnsFalse(t *testing.T) {
	_, ok := rawUserIDToInt64("not-a-number")
	if ok {
		t.Fatal("expected false for unsupported type")
	}
}

// ── upsertGoAdminUser ─────────────────────────────────────────────────────────

func TestUpsertGoAdminUserSuccess(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"id"}, []driver.Value{int64(42)}), nil
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	id, err := upsertGoAdminUser(context.Background(), db, "admin@test.com", "Admin User", "hash")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if id != 42 {
		t.Fatalf("expected id=42, got %d", id)
	}
}

func TestUpsertGoAdminUserQueryError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return nil, fmt.Errorf("insert failed")
		},
	})
	_, err := upsertGoAdminUser(context.Background(), db, "admin@test.com", "Admin", "hash")
	if err == nil {
		t.Fatal("expected error when INSERT fails")
	}
}

func TestUpsertGoAdminUserExecError(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"id"}, []driver.Value{int64(42)}), nil
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return nil, fmt.Errorf("exec failed")
		},
	})
	_, err := upsertGoAdminUser(context.Background(), db, "admin@test.com", "Admin", "hash")
	if err == nil {
		t.Fatal("expected error when role-user exec fails")
	}
}

// ── resolveGoAdminAppUserID ───────────────────────────────────────────────────

func ginCtxWithCookie(name, value string) *gin.Context {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest("GET", "/", nil)
	if name != "" {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	ctx.Request = req
	return ctx
}

func TestResolveGoAdminAppUserIDNoCookie(t *testing.T) {
	ctx := ginCtxWithCookie("", "")
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	id, ok := resolveGoAdminAppUserID(ctx, db)
	if ok || id != "" {
		t.Fatal("expected false when cookie is missing")
	}
}

func TestResolveGoAdminAppUserIDSessionNotFound(t *testing.T) {
	ctx := ginCtxWithCookie("go_admin_session", "token-123")
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return noRows("values"), nil
		},
	})
	_, ok := resolveGoAdminAppUserID(ctx, db)
	if ok {
		t.Fatal("expected false when session row not found")
	}
}

func TestResolveGoAdminAppUserIDInvalidJSON(t *testing.T) {
	ctx := ginCtxWithCookie("go_admin_session", "token-123")
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"values"}, []driver.Value{"not-valid-json"}), nil
		},
	})
	_, ok := resolveGoAdminAppUserID(ctx, db)
	if ok {
		t.Fatal("expected false for invalid session JSON")
	}
}

func TestResolveGoAdminAppUserIDNoUserIDKey(t *testing.T) {
	ctx := ginCtxWithCookie("go_admin_session", "token-123")
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"values"}, []driver.Value{`{"other_key":"val"}`}), nil
		},
	})
	_, ok := resolveGoAdminAppUserID(ctx, db)
	if ok {
		t.Fatal("expected false when user_id not in session map")
	}
}

func TestResolveGoAdminAppUserIDMalformedUserIDType(t *testing.T) {
	ctx := ginCtxWithCookie("go_admin_session", "token-123")
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow([]string{"values"}, []driver.Value{`{"user_id":"abc"}`}), nil
		},
	})
	_, ok := resolveGoAdminAppUserID(ctx, db)
	if ok {
		t.Fatal("expected false when session user_id is malformed type")
	}
}

func TestResolveGoAdminAppUserIDSuccess(t *testing.T) {
	ctx := ginCtxWithCookie("go_admin_session", "token-123")
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"values"}, []driver.Value{`{"user_id":1.0}`}), nil
			case 2:
				return oneRow([]string{"username"}, []driver.Value{"admin@test.com"}), nil
			case 3:
				return oneRow([]string{"user_id"}, []driver.Value{"user-abc"}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
	})
	id, ok := resolveGoAdminAppUserID(ctx, db)
	if !ok {
		t.Fatal("expected success")
	}
	if id != "user-abc" {
		t.Fatalf("expected 'user-abc', got %q", id)
	}
}

func TestResolveGoAdminAppUserIDUserEmailNotFound(t *testing.T) {
	ctx := ginCtxWithCookie("go_admin_session", "token-123")
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"values"}, []driver.Value{`{"user_id":1.0}`}), nil
			case 2:
				return noRows("username"), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
	})
	_, ok := resolveGoAdminAppUserID(ctx, db)
	if ok {
		t.Fatal("expected false when goadmin_users row not found")
	}
}

func TestResolveGoAdminAppUserIDAppUserNotFound(t *testing.T) {
	ctx := ginCtxWithCookie("go_admin_session", "token-123")
	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow([]string{"values"}, []driver.Value{`{"user_id":1.0}`}), nil
			case 2:
				return oneRow([]string{"username"}, []driver.Value{"admin@test.com"}), nil
			case 3:
				return noRows("user_id"), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
	})
	_, ok := resolveGoAdminAppUserID(ctx, db)
	if ok {
		t.Fatal("expected false when app user_id not found")
	}
}

// ── appLoginProcessor ─────────────────────────────────────────────────────────

func newLoginRequest(body string) *goadminctx.Context {
	req := httptest.NewRequest("POST", "/signin", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return goadminctx.NewContext(req)
}

func TestAppLoginProcessorEmptyCredentials(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	processor := appLoginProcessor(db)
	_, ok, _ := processor(newLoginRequest(""))
	if ok {
		t.Fatal("expected false for empty credentials")
	}
}

func TestAppLoginProcessorTooLongEmail(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	processor := appLoginProcessor(db)
	longEmail := strings.Repeat("a", maxAdminEmailLength+1) + "@t.com"
	_, ok, _ := processor(newLoginRequest("username=" + longEmail + "&password=x"))
	if ok {
		t.Fatal("expected false for too-long email")
	}
}

func TestAppLoginProcessorTooLongPassword(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{})
	processor := appLoginProcessor(db)
	longPass := strings.Repeat("x", maxAdminPasswordLength+1)
	_, ok, _ := processor(newLoginRequest("username=a@b.com&password=" + longPass))
	if ok {
		t.Fatal("expected false for too-long password")
	}
}

func TestAppLoginProcessorUserNotFound(t *testing.T) {
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return noRows("nama_lengkap", "role", "email", "password_hash"), nil
		},
	})
	processor := appLoginProcessor(db)
	_, ok, msg := processor(newLoginRequest("username=admin@test.com&password=StrongPass123!"))
	if ok {
		t.Fatal("expected false when user not found")
	}
	if msg == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestAppLoginProcessorWrongPassword(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("CorrectPass999!"), bcrypt.MinCost)
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			return oneRow(
				[]string{"nama_lengkap", "role", "email", "password_hash"},
				[]driver.Value{"Admin", "admin", "admin@test.com", string(hash)},
			), nil
		},
	})
	processor := appLoginProcessor(db)
	_, ok, _ := processor(newLoginRequest("username=admin@test.com&password=WrongPass000!"))
	if ok {
		t.Fatal("expected false for wrong password")
	}
}

func TestAppLoginProcessorSuccess(t *testing.T) {
	const testPass = "StrongPass123!"
	hash, err := bcrypt.GenerateFromPassword([]byte(testPass), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}

	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1:
				return oneRow(
					[]string{"nama_lengkap", "role", "email", "password_hash"},
					[]driver.Value{"Admin User", "admin", "admin@test.com", string(hash)},
				), nil
			case 2:
				return oneRow([]string{"id"}, []driver.Value{int64(1)}), nil
			}
			return nil, fmt.Errorf("unexpected query #%d", queryCount)
		},
		execFn: func(_ string, _ []driver.NamedValue) (driver.Result, error) {
			return adminFakeResult{affected: 1}, nil
		},
	})
	processor := appLoginProcessor(db)
	user, ok, msg := processor(newLoginRequest("username=admin@test.com&password=" + testPass))
	if !ok {
		t.Fatalf("expected success, got message: %q", msg)
	}
	if user.UserName != "admin@test.com" {
		t.Fatalf("expected username 'admin@test.com', got %q", user.UserName)
	}
}

func TestAppLoginProcessorUpsertError(t *testing.T) {
	const testPass = "StrongPass123!"
	hash, _ := bcrypt.GenerateFromPassword([]byte(testPass), bcrypt.MinCost)

	queryCount := 0
	db := newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(_ string, _ []driver.NamedValue) (driver.Rows, error) {
			queryCount++
			switch queryCount {
			case 1: // SELECT users → success
				return oneRow(
					[]string{"nama_lengkap", "role", "email", "password_hash"},
					[]driver.Value{"Admin User", "admin", "admin@test.com", string(hash)},
				), nil
			default: // INSERT INTO goadmin_users RETURNING id → fails
				return nil, fmt.Errorf("db error")
			}
		},
	})
	processor := appLoginProcessor(db)
	_, ok, _ := processor(newLoginRequest("username=admin@test.com&password=" + testPass))
	if ok {
		t.Fatal("expected false when upsertGoAdminUser fails")
	}
}
