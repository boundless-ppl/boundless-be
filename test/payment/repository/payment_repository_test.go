package repository_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"boundless-be/errs"
	"boundless-be/model"
	"boundless-be/repository"

	"github.com/jackc/pgx/v5/pgconn"
)

type fakeResult struct{ affected int64 }

func (r fakeResult) LastInsertId() (int64, error) { return 0, nil }
func (r fakeResult) RowsAffected() (int64, error) { return r.affected, nil }

type fakeRows struct {
	columns []string
	rows    [][]driver.Value
	idx     int
}

func (r *fakeRows) Columns() []string { return r.columns }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

type fakeBehavior struct {
	execFn  func(query string, args []driver.NamedValue) (driver.Result, error)
	queryFn func(query string, args []driver.NamedValue) (driver.Rows, error)
}

type fakeDriver struct{ behavior *fakeBehavior }

func (d *fakeDriver) Open(name string) (driver.Conn, error) {
	return &fakeConn{behavior: d.behavior}, nil
}

type fakeConn struct{ behavior *fakeBehavior }

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (c *fakeConn) Close() error              { return nil }
func (c *fakeConn) Begin() (driver.Tx, error) { return &fakeTx{}, nil }
func (c *fakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.behavior.execFn == nil {
		return fakeResult{affected: 1}, nil
	}
	return c.behavior.execFn(query, args)
}
func (c *fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.behavior.queryFn == nil {
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}
	return c.behavior.queryFn(query, args)
}

type fakeTx struct{}

func (t *fakeTx) Commit() error   { return nil }
func (t *fakeTx) Rollback() error { return nil }

var seq int

func newFakeDB(t *testing.T, behavior *fakeBehavior) *sql.DB {
	t.Helper()
	seq++
	driverName := fmt.Sprintf("payment_repo_fakedb_%d", seq)
	sql.Register(driverName, &fakeDriver{behavior: behavior})
	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("open fake db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestPaymentRepositoryImplementsContract(t *testing.T) {
	var _ repository.PaymentRepository = (*repository.DBPaymentRepository)(nil)
}

const THE_SCHOLAR = "The Scholar"
const USER_SUB_ID = "user-1"

func TestCreatePaymentRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		if !strings.Contains(query, "INSERT INTO payments") {
			t.Fatalf("unexpected query: %s", query)
		}
		return fakeResult{affected: 1}, nil
	}})
	repo := repository.NewPaymentRepository(db)
	now := time.Now().UTC()
	exp := now.Add(time.Hour)

	_, err := repo.CreatePayment(context.Background(), model.Payment{
		PaymentID:              "pay-1",
		TransactionID:          "tx-1",
		UserID:                 USER_SUB_ID,
		SubscriptionID:         "sub-1",
		PackageNameSnapshot:    THE_SCHOLAR,
		DurationMonthsSnapshot: 3,
		PriceAmountSnapshot:    100,
		BenefitsSnapshot:       []string{"a"},
		PaymentChannel:         "qris_manual",
		QrisImageURL:           "-",
		Status:                 model.PaymentStatusPending,
		ExpiredAt:              &exp,
		CreatedAt:              now,
		UpdatedAt:              now,
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestFindPaymentByIDAndUserNotFoundRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{
			"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot",
			"price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url",
			"status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at",
		}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindPaymentByIDAndUser(context.Background(), "missing", USER_SUB_ID)
	if !errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotFound, err)
	}
}

func TestAttachPaymentProofDocumentNotPendingRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
			if strings.Contains(query, "UPDATE payments") {
				return fakeResult{affected: 0}, nil
			}
			return fakeResult{affected: 0}, nil
		},
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "SELECT status FROM payments") {
				return &fakeRows{columns: []string{"status"}, rows: [][]driver.Value{{"success"}}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewPaymentRepository(db)

	err := repo.AttachPaymentProofDocument(context.Background(), "pay-1", USER_SUB_ID, "doc-1")
	if !errors.Is(err, errs.ErrPaymentNotPending) {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotPending, err)
	}
}

func TestListActiveSubscriptionsRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "FROM subscriptions") {
			t.Fatalf("unexpected query: %s", query)
		}
		return &fakeRows{columns: []string{"subscription_id", "package_key", "name", "description", "duration_months", "price_amount", "benefits_json", "is_active", "created_at", "updated_at", "normal_price_amount", "discount_price_amount"}, rows: [][]driver.Value{{"sub-1", "scholar", THE_SCHOLAR, "desc", int64(3), int64(100), []byte(`["a","b"]`), true, now, now, int64(149000), int64(39000)}}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	items, err := repo.ListActiveSubscriptions(context.Background())
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(items) != 1 || items[0].SubscriptionID != "sub-1" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestFindActiveSubscriptionByIDNotFoundRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{"subscription_id", "package_key", "name", "description", "duration_months", "price_amount", "benefits_json", "is_active", "created_at", "updated_at", "normal_price_amount", "discount_price_amount"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindActiveSubscriptionByID(context.Background(), "missing")
	if !errors.Is(err, errs.ErrSubscriptionNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrSubscriptionNotFound, err)
	}
}

func TestCreateDocumentRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		if !strings.Contains(query, "INSERT INTO documents") {
			t.Fatalf("unexpected query: %s", query)
		}
		return fakeResult{affected: 1}, nil
	}})
	repo := repository.NewPaymentRepository(db)
	now := time.Now().UTC()

	_, err := repo.CreateDocument(context.Background(), model.Document{
		DocumentID:       "doc-1",
		UserID:           USER_SUB_ID,
		OriginalFilename: "proof.pdf",
		StoragePath:      "uploads/proof.pdf",
		PublicURL:        "http://local/proof.pdf",
		MIMEType:         "application/pdf",
		SizeBytes:        123,
		DocumentType:     model.DocumentTypePaymentProof,
		UploadedAt:       now,
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestFindPaymentByIDRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{{"pay-1", "tx-1", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "pending", nil, nil, nil, nil, nil, now.Add(time.Hour), now, now}}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindPaymentByID(context.Background(), "pay-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.PaymentID != "pay-1" {
		t.Fatalf("unexpected payment: %+v", out)
	}
}

func TestFindLatestPendingPaymentByUserRepository(t *testing.T) {
	now := time.Now().UTC()
	expiresSoon := now.Add(time.Hour)
	expiresLater := now.Add(2 * time.Hour)
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "expired_at >") || !strings.Contains(query, "ORDER BY created_at DESC") {
			t.Fatalf("unexpected query: %s", query)
		}
		return &fakeRows{
			columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"},
			rows: [][]driver.Value{
				{"pay-latest", "tx-latest", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "pending", nil, nil, nil, nil, nil, expiresLater, now, now},
				{"pay-old", "tx-old", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "pending", nil, nil, nil, nil, nil, expiresSoon, now.Add(-time.Hour), now.Add(-time.Hour)},
			},
		}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindLatestPendingPaymentByUser(context.Background(), USER_SUB_ID, now)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.PaymentID != "pay-latest" {
		t.Fatalf("expected latest payment, got %+v", out)
	}
}

func TestFindPremiumCoverageEndAtRepository(t *testing.T) {
	end := time.Now().UTC().AddDate(0, 1, 0)
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{"max"}, rows: [][]driver.Value{{end}}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindPremiumCoverageEndAt(context.Background(), USER_SUB_ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out == nil {
		t.Fatal("expected non-nil end date")
	}
}

func TestFindCurrentPremiumSubscriptionRepositoryMergesContiguousRows(t *testing.T) {
	start1 := time.Date(2026, time.March, 19, 13, 48, 14, 0, time.UTC)
	start2 := start1.AddDate(0, 3, 0)
	start3 := start2.AddDate(0, 3, 0)
	ref := start1.AddDate(0, 1, 0)
	end3 := start3.AddDate(0, 3, 0)
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "FROM user_subscriptions") {
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		}
		return &fakeRows{columns: []string{"user_subscription_id", "user_id", "subscription_id", "source_payment_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "start_date", "end_date", "created_at"}, rows: [][]driver.Value{
			{"us-1", USER_SUB_ID, "sub-1", "pay-1", THE_SCHOLAR, int64(3), int64(100), start1, start2, start1},
			{"us-2", USER_SUB_ID, "sub-1", "pay-2", THE_SCHOLAR, int64(3), int64(100), start2, start3, start2},
			{"us-3", USER_SUB_ID, "sub-1", "pay-3", THE_SCHOLAR, int64(3), int64(100), start3, end3, start3},
		}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindCurrentPremiumSubscription(context.Background(), USER_SUB_ID, ref)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !out.StartDate.Equal(start1) {
		t.Fatalf("expected start %s, got %s", start1, out.StartDate)
	}
	if !out.EndDate.Equal(end3) {
		t.Fatalf("expected end %s, got %s", end3, out.EndDate)
	}
}

func TestListAdminPaymentsRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		proofID := "doc-1"
		proofURL := "http://local/doc-1"
		expiredAt := now.Add(24 * time.Hour)
		return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "nama_lengkap", "email", "package_name_snapshot", "price_amount_snapshot", "normal_amount", "status", "created_at", "expired_at", "proof_document_id", "public_url"}, rows: [][]driver.Value{{"pay-1", "tx-1", "user-1", "Alice", "alice@example.com", "The Scholar", int64(100), int64(1000), "pending", now, expiredAt, proofID, proofURL}}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	items, err := repo.ListAdminPayments(context.Background(), repository.PaymentListParams{Since: now.Add(-time.Hour), Limit: 10, Offset: 0})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(items) != 1 || items[0].PaymentID != "pay-1" {
		t.Fatalf("unexpected items: %+v", items)
	}
	if items[0].UserEmail != "alice@example.com" {
		t.Fatalf("expected user email alice@example.com, got %s", items[0].UserEmail)
	}
	if items[0].ExpiredAt.IsZero() {
		t.Fatalf("expected expired_at to be populated")
	}
}

func TestListPendingPaymentNotificationsRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "nama_lengkap", "email", "package_name_snapshot", "price_amount_snapshot", "public_url", "created_at"}, rows: [][]driver.Value{{"pay-1", "tx-1", USER_SUB_ID, "Alice", "alice@example.com", THE_SCHOLAR, int64(100), "http://local/doc-1", now}}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	items, err := repo.ListPendingPaymentNotifications(context.Background(), 5)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(items) != 1 || items[0].PaymentID != "pay-1" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestMarkPaymentNotificationSentRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		if !strings.Contains(query, "admin_notified_at") {
			t.Fatalf("unexpected query: %s", query)
		}
		return fakeResult{affected: 1}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	err := repo.MarkPaymentNotificationSent(context.Background(), "pay-1", time.Now().UTC())
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestMarkPaymentSuccessBeginTxErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("query failed")
	}})
	repo := repository.NewPaymentRepository(db)

	_, _, err := repo.MarkPaymentSuccess(context.Background(), repository.MarkPaymentSuccessParams{PaymentID: "pay-1", VerifiedBy: "admin-1", StartDate: time.Now().UTC()})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFindUserSubscriptionByPaymentIDRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "FROM user_subscriptions") {
			return &fakeRows{columns: []string{"user_subscription_id", "user_id", "subscription_id", "source_payment_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "start_date", "end_date", "created_at"}, rows: [][]driver.Value{{"us-1", USER_SUB_ID, "sub-1", "pay-1", THE_SCHOLAR, int64(3), int64(100), now, now.AddDate(0, 3, 0), now}}}, nil
		}
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindUserSubscriptionByPaymentID(context.Background(), "pay-1", USER_SUB_ID)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.UserSubscriptionID != "us-1" {
		t.Fatalf("unexpected subscription: %+v", out)
	}
}

func TestMarkPaymentSuccessRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "FOR UPDATE") {
				return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{{"pay-1", "tx-1", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "pending", nil, nil, nil, nil, nil, now.Add(time.Hour), now, now}}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
		execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
			return fakeResult{affected: 1}, nil
		},
	})
	repo := repository.NewPaymentRepository(db)

	payment, sub, err := repo.MarkPaymentSuccess(context.Background(), repository.MarkPaymentSuccessParams{
		PaymentID:  "pay-1",
		VerifiedBy: "admin-1",
		StartDate:  now,
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if payment.Status != model.PaymentStatusSuccess || sub.UserSubscriptionID == "" {
		t.Fatalf("unexpected outputs payment=%+v sub=%+v", payment, sub)
	}
}

func TestMarkPaymentFailedNotFoundRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "RETURNING") {
			return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{}}, nil
		}
		if strings.Contains(query, "SELECT status FROM payments") {
			return &fakeRows{columns: []string{"status"}, rows: [][]driver.Value{}}, nil
		}
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.MarkPaymentFailed(context.Background(), repository.MarkPaymentFailedParams{PaymentID: "missing", VerifiedBy: "admin-1"})
	if !errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotFound, err)
	}
}

func TestFindActiveSubscriptionByIDRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{"subscription_id", "package_key", "name", "description", "duration_months", "price_amount", "benefits_json", "is_active", "created_at", "updated_at", "normal_price_amount", "discount_price_amount"}, rows: [][]driver.Value{{"sub-1", "scholar", THE_SCHOLAR, "desc", int64(3), int64(100), []byte(`["a"]`), true, now, now, int64(149000), int64(39000)}}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindActiveSubscriptionByID(context.Background(), "sub-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.SubscriptionID != "sub-1" {
		t.Fatalf("unexpected subscription: %+v", out)
	}
}

func TestFindPaymentByIDNotFoundRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindPaymentByID(context.Background(), "missing")
	if !errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotFound, err)
	}
}

func TestAttachPaymentProofDocumentSuccessRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		return fakeResult{affected: 1}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	err := repo.AttachPaymentProofDocument(context.Background(), "pay-1", USER_SUB_ID, "doc-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestAttachPaymentProofDocumentNotFoundRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
			if strings.Contains(query, "UPDATE payments") {
				return fakeResult{affected: 0}, nil
			}
			return fakeResult{affected: 0}, nil
		},
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "SELECT status FROM payments") {
				return &fakeRows{columns: []string{"status"}, rows: [][]driver.Value{}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
	})
	repo := repository.NewPaymentRepository(db)

	err := repo.AttachPaymentProofDocument(context.Background(), "pay-1", USER_SUB_ID, "doc-1")
	if !errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotFound, err)
	}
}

func TestMarkPaymentSuccessNotPendingRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "FOR UPDATE") {
			return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{{"pay-1", "tx-1", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "success", nil, nil, nil, nil, nil, now.Add(time.Hour), now, now}}}, nil
		}
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, _, err := repo.MarkPaymentSuccess(context.Background(), repository.MarkPaymentSuccessParams{PaymentID: "pay-1", VerifiedBy: "admin-1", StartDate: now})
	if !errors.Is(err, errs.ErrPaymentNotPending) {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotPending, err)
	}
}

func TestMarkPaymentFailedNotPendingRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "RETURNING") {
			return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{}}, nil
		}
		if strings.Contains(query, "SELECT status FROM payments") {
			return &fakeRows{columns: []string{"status"}, rows: [][]driver.Value{{"success"}}}, nil
		}
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.MarkPaymentFailed(context.Background(), repository.MarkPaymentFailedParams{PaymentID: "pay-1", VerifiedBy: "admin-1"})
	if !errors.Is(err, errs.ErrPaymentNotPending) {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotPending, err)
	}
}

// ── CreatePayment FK violations ───────────────────────────────────────────────

func TestCreatePaymentUserFKViolationRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		return nil, &pgconn.PgError{Code: "23503", ConstraintName: "payments_user_id_fkey"}
	}})
	repo := repository.NewPaymentRepository(db)
	now := time.Now().UTC()

	_, err := repo.CreatePayment(context.Background(), model.Payment{
		PaymentID:     "pay-1",
		TransactionID: "tx-1",
		UserID:        "ghost-user",
		Status:        model.PaymentStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("expected %v for user FK violation, got %v", errs.ErrUnauthorized, err)
	}
}

func TestCreatePaymentSubscriptionFKViolationRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		return nil, &pgconn.PgError{Code: "23503", ConstraintName: "payments_subscription_id_fkey"}
	}})
	repo := repository.NewPaymentRepository(db)
	now := time.Now().UTC()

	_, err := repo.CreatePayment(context.Background(), model.Payment{
		PaymentID:      "pay-1",
		TransactionID:  "tx-1",
		UserID:         USER_SUB_ID,
		SubscriptionID: "stale-sub",
		Status:         model.PaymentStatusPending,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if !errors.Is(err, errs.ErrSubscriptionNotFound) {
		t.Fatalf("expected %v for subscription FK violation, got %v", errs.ErrSubscriptionNotFound, err)
	}
}

func TestCreatePaymentExecErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)
	now := time.Now().UTC()

	_, err := repo.CreatePayment(context.Background(), model.Payment{
		PaymentID:     "pay-1",
		TransactionID: "tx-1",
		UserID:        USER_SUB_ID,
		Status:        model.PaymentStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err == nil {
		t.Fatal("expected error from CreatePayment when exec fails")
	}
}

// ── MarkPaymentSuccess payment not found (FOR UPDATE returns no rows) ──────────

func TestMarkPaymentSuccessPaymentNotFoundRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, _, err := repo.MarkPaymentSuccess(context.Background(), repository.MarkPaymentSuccessParams{
		PaymentID:  "missing",
		VerifiedBy: "admin-1",
		StartDate:  time.Now().UTC(),
	})
	if !errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected %v when payment not found, got %v", errs.ErrPaymentNotFound, err)
	}
}

// ── FindCurrentPremiumSubscription algorithm paths ────────────────────────────

func TestFindCurrentPremiumSubscriptionDisjointWindowRepository(t *testing.T) {
	t1 := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	t2 := t1.AddDate(0, 3, 0)
	t3 := t2.AddDate(0, 1, 0) // gap: t2 -> t3
	t4 := t3.AddDate(0, 3, 0)
	ref := t1.AddDate(0, 1, 0) // inside [t1, t2]

	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "FROM user_subscriptions") {
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		}
		return &fakeRows{
			columns: []string{"user_subscription_id", "user_id", "subscription_id", "source_payment_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "start_date", "end_date", "created_at"},
			rows: [][]driver.Value{
				{"us-1", USER_SUB_ID, "sub-1", "pay-1", THE_SCHOLAR, int64(3), int64(100), t1, t2, t1},
				{"us-2", USER_SUB_ID, "sub-1", "pay-2", THE_SCHOLAR, int64(3), int64(100), t3, t4, t3},
			},
		}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindCurrentPremiumSubscription(context.Background(), USER_SUB_ID, ref)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !out.StartDate.Equal(t1) || !out.EndDate.Equal(t2) {
		t.Fatalf("expected window [%s, %s], got [%s, %s]", t1, t2, out.StartDate, out.EndDate)
	}
}

// ── scanPayment nullable fields (Valid=true branches) ─────────────────────────

func TestScanPaymentNullableFieldsRepository(t *testing.T) {
	now := time.Now().UTC()
	paidAt := now.Add(-time.Hour)
	verifiedAt := now.Add(-30 * time.Minute)

	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{
			columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"},
			rows: [][]driver.Value{
				{"pay-1", "tx-1", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "success", "approved", "doc-42", "admin-7", verifiedAt, paidAt, now.Add(time.Hour), now, now},
			},
		}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindPaymentByID(context.Background(), "pay-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.AdminNote == nil || *out.AdminNote != "approved" {
		t.Fatalf("expected admin note 'approved', got %v", out.AdminNote)
	}
	if out.ProofDocumentID == nil || *out.ProofDocumentID != "doc-42" {
		t.Fatalf("expected proof_document_id 'doc-42', got %v", out.ProofDocumentID)
	}
	if out.VerifiedBy == nil || *out.VerifiedBy != "admin-7" {
		t.Fatalf("expected verified_by 'admin-7', got %v", out.VerifiedBy)
	}
	if out.VerifiedAt == nil {
		t.Fatal("expected verified_at to be non-nil")
	}
	if out.PaidAt == nil {
		t.Fatal("expected paid_at to be non-nil")
	}
	if out.NormalPriceSnapshot == nil || *out.NormalPriceSnapshot != 149000 {
		t.Fatalf("expected normal_price_snapshot 149000, got %v", out.NormalPriceSnapshot)
	}
	if out.DiscountPriceSnapshot == nil || *out.DiscountPriceSnapshot != 39000 {
		t.Fatalf("expected discount_price_snapshot 39000, got %v", out.DiscountPriceSnapshot)
	}
}

// ── FindPaymentByIDAndUser success path ───────────────────────────────────────

func TestFindPaymentByIDAndUserSuccessRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{
			columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"},
			rows: [][]driver.Value{
				{"pay-1", "tx-1", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "pending", nil, nil, nil, nil, nil, now.Add(time.Hour), now, now},
			},
		}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindPaymentByIDAndUser(context.Background(), "pay-1", USER_SUB_ID)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.PaymentID != "pay-1" {
		t.Fatalf("expected payment_id 'pay-1', got %s", out.PaymentID)
	}
	if out.UserID != USER_SUB_ID {
		t.Fatalf("expected user_id %s, got %s", USER_SUB_ID, out.UserID)
	}
}

// ── FindLatestPendingPaymentByUser not found ──────────────────────────────────

func TestFindLatestPendingPaymentByUserNotFoundRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{
			columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"},
			rows:    [][]driver.Value{},
		}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindLatestPendingPaymentByUser(context.Background(), USER_SUB_ID, time.Now().UTC())
	if !errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected %v for empty result, got %v", errs.ErrPaymentNotFound, err)
	}
}

// ── FindPremiumCoverageEndAt NULL result -> nil, nil ───────────────────────────

func TestFindPremiumCoverageEndAtNullResultRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{columns: []string{"max"}, rows: [][]driver.Value{{nil}}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindPremiumCoverageEndAt(context.Background(), USER_SUB_ID, time.Now().UTC())
	if err != nil {
		t.Fatalf("expected nil error for NULL max, got %v", err)
	}
	if out != nil {
		t.Fatalf("expected nil result for NULL max, got %v", out)
	}
}

// ── FindCurrentPremiumSubscription ref in second contiguous block ─────────────

func TestFindCurrentPremiumSubscriptionRefInSecondBlockRepository(t *testing.T) {
	t1 := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	t2 := t1.AddDate(0, 3, 0)  // end of first block: Apr
	t3 := t2.AddDate(0, 1, 0)  // start of second block: May (gap: Apr->May)
	t4 := t3.AddDate(0, 3, 0)  // end of second block: Aug
	ref := t3.AddDate(0, 1, 0) // reference = June, inside [May, Aug]

	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "FROM user_subscriptions") {
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		}
		return &fakeRows{
			columns: []string{"user_subscription_id", "user_id", "subscription_id", "source_payment_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "start_date", "end_date", "created_at"},
			rows: [][]driver.Value{
				{"us-1", USER_SUB_ID, "sub-1", "pay-1", THE_SCHOLAR, int64(3), int64(100), t1, t2, t1},
				{"us-2", USER_SUB_ID, "sub-1", "pay-2", THE_SCHOLAR, int64(3), int64(100), t3, t4, t3},
			},
		}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.FindCurrentPremiumSubscription(context.Background(), USER_SUB_ID, ref)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !out.StartDate.Equal(t3) || !out.EndDate.Equal(t4) {
		t.Fatalf("expected window [%s, %s], got [%s, %s]", t3, t4, out.StartDate, out.EndDate)
	}
}

func TestFindCurrentPremiumSubscriptionNotFoundRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "FROM user_subscriptions") {
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		}
		return &fakeRows{
			columns: []string{"user_subscription_id", "user_id", "subscription_id", "source_payment_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "start_date", "end_date", "created_at"},
			rows:    [][]driver.Value{},
		}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindCurrentPremiumSubscription(context.Background(), USER_SUB_ID, time.Now().UTC())
	if !errors.Is(err, errs.ErrPremiumSubscriptionNotFound) {
		t.Fatalf("expected %v, got %v", errs.ErrPremiumSubscriptionNotFound, err)
	}
}

// ── error propagation paths ─────────────────────────────────────────

func TestListActiveSubscriptionsQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.ListActiveSubscriptions(context.Background())
	if err == nil {
		t.Fatal("expected error from ListActiveSubscriptions when query fails")
	}
}

func TestFindActiveSubscriptionByIDQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindActiveSubscriptionByID(context.Background(), "sub-1")
	if err == nil || errors.Is(err, errs.ErrSubscriptionNotFound) {
		t.Fatalf("expected non-ErrSubscriptionNotFound error, got %v", err)
	}
}

func TestCreateDocumentExecErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.CreateDocument(context.Background(), model.Document{
		DocumentID:   "doc-1",
		UserID:       USER_SUB_ID,
		DocumentType: model.DocumentTypePaymentProof,
		UploadedAt:   time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("expected error from CreateDocument when exec fails")
	}
}

func TestFindPaymentByIDQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindPaymentByID(context.Background(), "pay-1")
	if err == nil || errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected non-ErrPaymentNotFound error, got %v", err)
	}
}

func TestFindPaymentByIDAndUserQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindPaymentByIDAndUser(context.Background(), "pay-1", USER_SUB_ID)
	if err == nil || errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected non-ErrPaymentNotFound error, got %v", err)
	}
}

func TestFindLatestPendingPaymentByUserQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindLatestPendingPaymentByUser(context.Background(), USER_SUB_ID, time.Now().UTC())
	if err == nil || errors.Is(err, errs.ErrPaymentNotFound) {
		t.Fatalf("expected non-ErrPaymentNotFound error, got %v", err)
	}
}

func TestFindUserSubscriptionByPaymentIDScanErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindUserSubscriptionByPaymentID(context.Background(), "pay-1", USER_SUB_ID)
	if err == nil {
		t.Fatal("expected error from FindUserSubscriptionByPaymentID when scan fails")
	}
}

func TestFindPremiumCoverageEndAtScanErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindPremiumCoverageEndAt(context.Background(), USER_SUB_ID, time.Now().UTC())
	if err == nil {
		t.Fatal("expected error from FindPremiumCoverageEndAt when scan fails")
	}
}

func TestFindCurrentPremiumSubscriptionQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "FROM user_subscriptions") {
			return nil, errors.New("connection refused")
		}
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.FindCurrentPremiumSubscription(context.Background(), USER_SUB_ID, time.Now().UTC())
	if err == nil {
		t.Fatal("expected error from FindCurrentPremiumSubscription when query fails")
	}
}

func TestListAdminPaymentsQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.ListAdminPayments(context.Background(), repository.PaymentListParams{Since: time.Now().UTC(), Limit: 10})
	if err == nil {
		t.Fatal("expected error from ListAdminPayments when query fails")
	}
}

func TestListPendingPaymentNotificationsQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.ListPendingPaymentNotifications(context.Background(), 5)
	if err == nil {
		t.Fatal("expected error from ListPendingPaymentNotifications when query fails")
	}
}

func TestAttachPaymentProofDocumentExecErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	err := repo.AttachPaymentProofDocument(context.Background(), "pay-1", USER_SUB_ID, "doc-1")
	if err == nil {
		t.Fatal("expected error from AttachPaymentProofDocument when exec fails")
	}
}

func TestAttachPaymentProofDocumentStatusCheckErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{
		execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
			return fakeResult{affected: 0}, nil
		},
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			return nil, errors.New("connection refused")
		},
	})
	repo := repository.NewPaymentRepository(db)

	err := repo.AttachPaymentProofDocument(context.Background(), "pay-1", USER_SUB_ID, "doc-1")
	if err == nil || errors.Is(err, errs.ErrPaymentNotFound) || errors.Is(err, errs.ErrPaymentNotPending) {
		t.Fatalf("expected wrapped query error, got %v", err)
	}
}

func TestMarkPaymentNotificationSentExecErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
		return nil, errors.New("connection refused")
	}})
	repo := repository.NewPaymentRepository(db)

	err := repo.MarkPaymentNotificationSent(context.Background(), "pay-1", time.Now().UTC())
	if err == nil {
		t.Fatal("expected error from MarkPaymentNotificationSent when exec fails")
	}
}

func TestMarkPaymentSuccessInsertSubscriptionErrorRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "FOR UPDATE") {
				return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{{"pay-1", "tx-1", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "pending", nil, nil, nil, nil, nil, now.Add(time.Hour), now, now}}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
		execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
			if strings.Contains(query, "INSERT INTO user_subscriptions") {
				return nil, errors.New("connection refused")
			}
			return fakeResult{affected: 1}, nil
		},
	})
	repo := repository.NewPaymentRepository(db)

	_, _, err := repo.MarkPaymentSuccess(context.Background(), repository.MarkPaymentSuccessParams{
		PaymentID:  "pay-1",
		VerifiedBy: "admin-1",
		StartDate:  now,
	})
	if err == nil {
		t.Fatal("expected error from MarkPaymentSuccess when insert subscription fails")
	}
}

func TestMarkPaymentSuccessUpdatePaymentErrorRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{
		queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
			if strings.Contains(query, "FOR UPDATE") {
				return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{{"pay-1", "tx-1", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "pending", nil, nil, nil, nil, nil, now.Add(time.Hour), now, now}}}, nil
			}
			return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
		},
		execFn: func(query string, args []driver.NamedValue) (driver.Result, error) {
			if strings.Contains(query, "UPDATE payments") {
				return nil, errors.New("connection refused")
			}
			return fakeResult{affected: 1}, nil
		},
	})
	repo := repository.NewPaymentRepository(db)

	_, _, err := repo.MarkPaymentSuccess(context.Background(), repository.MarkPaymentSuccessParams{
		PaymentID:  "pay-1",
		VerifiedBy: "admin-1",
		StartDate:  now,
	})
	if err == nil {
		t.Fatal("expected error from MarkPaymentSuccess when update payment fails")
	}
}

func TestMarkPaymentFailedSuccessRepository(t *testing.T) {
	now := time.Now().UTC()
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "RETURNING") {
			return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{{"pay-1", "tx-1", USER_SUB_ID, "sub-1", THE_SCHOLAR, int64(3), int64(100), int64(149000), int64(39000), []byte(`["a"]`), "qris_manual", "-", "failed", nil, nil, "admin-1", now, nil, now.Add(time.Hour), now, now}}}, nil
		}
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	out, err := repo.MarkPaymentFailed(context.Background(), repository.MarkPaymentFailedParams{PaymentID: "pay-1", VerifiedBy: "admin-1"})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.PaymentID != "pay-1" || out.Status != model.PaymentStatusFailed {
		t.Fatalf("unexpected payment: %+v", out)
	}
}

func TestMarkPaymentFailedQueryErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "RETURNING") {
			return nil, errors.New("connection refused")
		}
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.MarkPaymentFailed(context.Background(), repository.MarkPaymentFailedParams{PaymentID: "pay-1", VerifiedBy: "admin-1"})
	if err == nil || errors.Is(err, errs.ErrPaymentNotFound) || errors.Is(err, errs.ErrPaymentNotPending) {
		t.Fatalf("expected wrapped query error, got %v", err)
	}
}

func TestMarkPaymentFailedStatusCheckErrorRepository(t *testing.T) {
	db := newFakeDB(t, &fakeBehavior{queryFn: func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if strings.Contains(query, "RETURNING") {
			return &fakeRows{columns: []string{"payment_id", "transaction_id", "user_id", "subscription_id", "package_name_snapshot", "duration_months_snapshot", "price_amount_snapshot", "normal_price_snapshot", "discount_price_snapshot", "benefits_snapshot_json", "payment_channel", "qris_image_url", "status", "admin_note", "proof_document_id", "verified_by", "verified_at", "paid_at", "expired_at", "created_at", "updated_at"}, rows: [][]driver.Value{}}, nil
		}
		if strings.Contains(query, "SELECT status FROM payments") {
			return nil, errors.New("connection refused")
		}
		return &fakeRows{columns: []string{"c"}, rows: [][]driver.Value{}}, nil
	}})
	repo := repository.NewPaymentRepository(db)

	_, err := repo.MarkPaymentFailed(context.Background(), repository.MarkPaymentFailedParams{PaymentID: "pay-1", VerifiedBy: "admin-1"})
	if err == nil || errors.Is(err, errs.ErrPaymentNotFound) || errors.Is(err, errs.ErrPaymentNotPending) {
		t.Fatalf("expected wrapped query error, got %v", err)
	}
}
