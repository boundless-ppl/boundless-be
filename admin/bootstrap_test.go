package admin

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goadminctx "github.com/GoAdminGroup/go-admin/context"
	"github.com/GoAdminGroup/go-admin/engine"
	"github.com/GoAdminGroup/go-admin/modules/config"
	"github.com/GoAdminGroup/go-admin/plugins/admin/modules/table"
	"github.com/gin-gonic/gin"
)

func newSetupFlowDB(t *testing.T, failQueryContains, failExecContains string) *sql.DB {
	t.Helper()

	return newAdminFakeDB(t, &adminFakeBehavior{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			q := strings.ToLower(query)
			if failQueryContains != "" && strings.Contains(q, strings.ToLower(failQueryContains)) {
				return nil, fmt.Errorf("forced query failure")
			}

			switch {
			case strings.Contains(q, "table_name = 'users'"):
				return oneRow([]string{"exists"}, []driver.Value{true}), nil
			case strings.Contains(q, "select user_id, role") && strings.Contains(q, "from users"):
				return oneRow([]string{"user_id", "role"}, []driver.Value{"user-admin-id", "admin"}), nil
			case strings.Contains(q, "insert into goadmin_users") && strings.Contains(q, "returning id"):
				return oneRow([]string{"id"}, []driver.Value{int64(1)}), nil
			case strings.Contains(q, "table_type = 'base table'"):
				return oneRow([]string{"table_name"}, []driver.Value{"users"}), nil
			case strings.Contains(q, "from information_schema.columns c"):
				return oneRow(
					[]string{"column_name", "data_type", "udt_name", "is_nullable", "is_primary"},
					[]driver.Value{"user_id", "uuid", "uuid", false, true},
				), nil
			case strings.Contains(q, "title = 'data management'"):
				return oneRow([]string{"id"}, []driver.Value{int64(100)}), nil
			case strings.Contains(q, "title = 'payment panel'") && strings.Contains(q, "limit 1"):
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case strings.Contains(q, "title = 'payment admin'"):
				return noRows("id"), nil
			case strings.Contains(q, "title = 'payment panel'") && strings.Contains(q, "order by id asc"):
				return oneRow([]string{"id"}, []driver.Value{int64(90)}), nil
			case strings.Contains(q, "select id, uri") && strings.Contains(q, "where parent_id = $1"):
				return noRows("id", "uri"), nil
			case strings.Contains(q, "where uri = $1") && strings.Contains(q, "order by id asc"):
				return noRows("id"), nil
			case strings.Contains(q, "where uri = $1") && strings.Contains(q, "limit 1"):
				uri, _ := args[0].Value.(string)
				switch uri {
				case "/info/users":
					return oneRow([]string{"id"}, []driver.Value{int64(200)}), nil
				case "/info/subscriptions":
					return oneRow([]string{"id"}, []driver.Value{int64(201)}), nil
				case "/info/admin_payment_subscribers_v":
					return oneRow([]string{"id"}, []driver.Value{int64(202)}), nil
				case "/info/admin_payment_requests_v":
					return oneRow([]string{"id"}, []driver.Value{int64(203)}), nil
				case "/payment-panel/status":
					return oneRow([]string{"id"}, []driver.Value{int64(204)}), nil
				default:
					return noRows("id"), nil
				}
			case strings.Contains(q, "table_name = 'funding_options'"):
				return oneRow([]string{"exists"}, []driver.Value{false}), nil
			default:
				return nil, fmt.Errorf("unexpected setup query: %s", q)
			}
		},
		execFn: func(query string, _ []driver.NamedValue) (driver.Result, error) {
			q := strings.ToLower(query)
			if failExecContains != "" && strings.Contains(q, strings.ToLower(failExecContains)) {
				return nil, fmt.Errorf("forced exec failure")
			}
			return adminFakeResult{affected: 1}, nil
		},
	})
}

func setValidSetupEnv(t *testing.T) {
	t.Helper()
	t.Setenv("SUPERUSER_EMAIL", "admin@example.com")
	t.Setenv("SUPERUSER_PASSWORD", "StrongPass123!")
	t.Setenv("SUPERUSER_NAME", "Admin")
}

func stubSetupEngine(t *testing.T, fn func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error)) {
	t.Helper()
	previous := setupAdminEngine
	setupAdminEngine = fn
	t.Cleanup(func() {
		setupAdminEngine = previous
	})
}

func stubRunAdminEngine(t *testing.T, fn func(*engine.Engine, *gin.Engine, *config.Config, *sql.DB, table.GeneratorList) error) {
	t.Helper()
	previous := runAdminEngine
	runAdminEngine = fn
	t.Cleanup(func() {
		runAdminEngine = previous
	})
}

func TestSetupRejectsNilDatabase(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	_, err := Setup(router, "postgres://unused", nil, nil)
	if err == nil {
		t.Fatal("expected error when app database is nil")
	}
}

func TestSetupFailsWhenSuperuserCredentialsInvalid(t *testing.T) {
	t.Setenv("SUPERUSER_EMAIL", "")
	t.Setenv("SUPERUSER_PASSWORD", "")
	router := gin.New()
	db := newSetupFlowDB(t, "", "")
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected error when superuser credentials are invalid")
	}
}

func TestSetupFailsWhenEnsureGoAdminSchemaFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "", "create table if not exists goadmin_users")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return &engine.Engine{}, nil
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected schema setup error")
	}
}

func TestSetupFailsWhenEnsureAppAdminUserFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "table_name = 'users'", "")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return &engine.Engine{}, nil
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected app admin user setup error")
	}
}

func TestSetupFailsWhenEnsureGoAdminSuperuserFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "insert into goadmin_users", "")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return &engine.Engine{}, nil
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected goadmin superuser setup error")
	}
}

func TestSetupFailsWhenEnsurePaymentAdminViewsFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "", "create or replace view admin_payment_subscribers_v")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return &engine.Engine{}, nil
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected payment admin views setup error")
	}
}

func TestSetupFailsWhenDiscoverTablesFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "table_type = 'base table'", "")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return &engine.Engine{}, nil
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected discover tables error")
	}
}

func TestSetupFailsWhenEnsureCRUDMenusFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "title = 'data management'", "")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return &engine.Engine{}, nil
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected CRUD menu setup error")
	}
}

func TestSetupFailsWhenEnsurePaymentAdminMenusFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "title = 'payment panel'", "")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return &engine.Engine{}, nil
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected payment panel menu setup error")
	}
}

func TestSetupFailsWhenEnsureScholarshipHubMenusFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "table_name = 'funding_options'", "")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return &engine.Engine{}, nil
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected scholarship hub menu setup error")
	}
}

func TestSetupReturnsErrorWhenEngineSetupFails(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "", "")
	stubSetupEngine(t, func(*gin.Engine, *config.Config, *sql.DB, table.GeneratorList) (*engine.Engine, error) {
		return nil, fmt.Errorf("engine setup failed")
	})
	_, err := Setup(router, "postgres://unused", db, nil)
	if err == nil {
		t.Fatal("expected engine setup error")
	}
}

func TestSetupSuccess(t *testing.T) {
	setValidSetupEnv(t)
	router := gin.New()
	db := newSetupFlowDB(t, "", "")
	fakeEngine := &engine.Engine{}
	var capturedGenerators table.GeneratorList

	stubSetupEngine(t, func(_ *gin.Engine, cfg *config.Config, _ *sql.DB, generators table.GeneratorList) (*engine.Engine, error) {
		if cfg == nil {
			t.Fatal("expected config to be passed to setupAdminEngine")
		}
		if cfg.IndexUrl != "/info/users" {
			t.Fatalf("expected index url /info/users, got %s", cfg.IndexUrl)
		}
		if _, ok := generators["users"]; !ok {
			t.Fatal("expected users generator to be registered")
		}
		capturedGenerators = generators
		return fakeEngine, nil
	})

	eng, err := Setup(router, "postgres://unused", db, nil)
	if err != nil {
		t.Fatalf("expected setup success, got %v", err)
	}
	if eng != fakeEngine {
		t.Fatal("expected setup to return engine from setupAdminEngine")
	}

	req := httptest.NewRequest(http.MethodGet, "/"+urlPrefix+"/payment-panel/status", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("expected payment panel route to redirect when unauthenticated, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/"+urlPrefix, nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("expected /%s to redirect, got %d", urlPrefix, rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/"+urlPrefix+"/", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("expected /%s/ to redirect, got %d", urlPrefix, rec.Code)
	}

	if capturedGenerators == nil {
		t.Fatal("expected generators to be captured")
	}
	generator, ok := capturedGenerators["users"]
	if !ok {
		t.Fatal("expected users generator in captured list")
	}
	tb := generator(goadminctx.NewContext(httptest.NewRequest(http.MethodGet, "/", nil)))
	if tb == nil {
		t.Fatal("expected generator to return non-nil table")
	}
}

func TestSetupAdminEngineReturnsErrorFromRunAdminEngine(t *testing.T) {
	stubRunAdminEngine(t, func(*engine.Engine, *gin.Engine, *config.Config, *sql.DB, table.GeneratorList) error {
		return fmt.Errorf("run engine failed")
	})
	_, err := setupAdminEngine(gin.New(), &config.Config{}, newSetupFlowDB(t, "", ""), table.GeneratorList{})
	if err == nil {
		t.Fatal("expected setupAdminEngine to return runAdminEngine error")
	}
}

func TestSetupAdminEngineSuccess(t *testing.T) {
	stubRunAdminEngine(t, func(*engine.Engine, *gin.Engine, *config.Config, *sql.DB, table.GeneratorList) error {
		return nil
	})
	eng, err := setupAdminEngine(gin.New(), &config.Config{}, newSetupFlowDB(t, "", ""), table.GeneratorList{})
	if err != nil {
		t.Fatalf("expected setupAdminEngine success, got %v", err)
	}
	if eng == nil {
		t.Fatal("expected non-nil engine from setupAdminEngine")
	}
}

// TestRunAdminEngineFailsWhenDatabaseUnavailable directly calls the real runAdminEngine
// body (without stubbing it) to verify that GoAdmin initialization failure surfaces as a
// Go error rather than a panic or silent no-op. Port 1 causes an immediate ECONNREFUSED
// so the test does not hang. The defer/recover guards against unexpected GoAdmin panics
// during library initialization, converting them into an error so the assertion still works.
func TestRunAdminEngineFailsWhenDatabaseUnavailable(t *testing.T) {
	eng := engine.Default()
	router := gin.New()
	db := newSetupFlowDB(t, "", "")
	cfg := &config.Config{
		Databases: config.DatabaseList{
			"default": {
				Driver: driverName,
				Dsn:    "postgres://x:x@localhost:1/x",
			},
		},
		UrlPrefix: urlPrefix,
	}

	var result error
	func() {
		defer func() {
			if r := recover(); r != nil {
				result = fmt.Errorf("GoAdmin panicked during init: %v", r)
			}
		}()
		result = runAdminEngine(eng, router, cfg, db, table.GeneratorList{})
	}()

	if result == nil {
		t.Fatal("expected runAdminEngine to fail when database is unavailable")
	}
}
