package service_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"boundless-be/errs"
	"boundless-be/model"
	"boundless-be/repository"
	"boundless-be/service"
)

type fakePaymentRepo struct {
	activeSubscriptions []model.Subscription
	activeSubsErr       error // for ListActiveSubscriptions error path
	activeSubByID       model.Subscription
	activeSubByIDErr    error

	createPaymentInput  model.Payment
	createPaymentOutput model.Payment
	createPaymentErr    error

	paymentByID           model.Payment
	paymentByIDErr        error
	paymentByUser         model.Payment
	paymentByUserErr      error
	userSubByPayment      model.UserSubscription
	userSubByPaymentErr   error
	premiumCoverageEnd    *time.Time
	premiumCoverageEndErr error // for FindPremiumCoverageEndAt error path

	listAdminParams repository.PaymentListParams
	listAdminItems  []repository.AdminPaymentItem
	listAdminErr    error

	createdDocuments []model.Document
	createDocErr     error
	attachProofArgs  struct {
		paymentID  string
		userID     string
		documentID string
	}
	attachProofErr     error
	markSuccessParams  repository.MarkPaymentSuccessParams
	markSuccessErr     error
	markSuccessOutput  model.Payment
	markSuccessUserSub model.UserSubscription
	markFailedParams   repository.MarkPaymentFailedParams
	markFailedOutput   model.Payment
	markFailedErr      error
	markSentPaymentID    string
	markSentAt           time.Time
	markSentErr          error
	listNotificationsErr error
	notifications        []repository.PendingPaymentNotification
}

func (f *fakePaymentRepo) ListActiveSubscriptions(ctx context.Context) ([]model.Subscription, error) {
	if f.activeSubsErr != nil {
		return nil, f.activeSubsErr
	}
	return f.activeSubscriptions, nil
}

func (f *fakePaymentRepo) FindActiveSubscriptionByID(ctx context.Context, subscriptionID string) (model.Subscription, error) {
	if f.activeSubByIDErr != nil {
		return model.Subscription{}, f.activeSubByIDErr
	}
	return f.activeSubByID, nil
}

func (f *fakePaymentRepo) CreatePayment(ctx context.Context, payment model.Payment) (model.Payment, error) {
	f.createPaymentInput = payment
	if f.createPaymentErr != nil {
		return model.Payment{}, f.createPaymentErr
	}
	if f.createPaymentOutput.PaymentID != "" {
		return f.createPaymentOutput, nil
	}
	return payment, nil
}

func (f *fakePaymentRepo) CreateDocument(ctx context.Context, doc model.Document) (model.Document, error) {
	if f.createDocErr != nil {
		return model.Document{}, f.createDocErr
	}
	f.createdDocuments = append(f.createdDocuments, doc)
	return doc, nil
}

func (f *fakePaymentRepo) FindPaymentByID(ctx context.Context, paymentID string) (model.Payment, error) {
	if f.paymentByIDErr != nil {
		return model.Payment{}, f.paymentByIDErr
	}
	return f.paymentByID, nil
}

func (f *fakePaymentRepo) FindPaymentByIDAndUser(ctx context.Context, paymentID, userID string) (model.Payment, error) {
	if f.paymentByUserErr != nil {
		return model.Payment{}, f.paymentByUserErr
	}
	return f.paymentByUser, nil
}

func (f *fakePaymentRepo) FindLatestPendingPaymentByUser(ctx context.Context, userID string, reference time.Time) (model.Payment, error) {
	if f.paymentByUserErr != nil {
		return model.Payment{}, f.paymentByUserErr
	}
	if f.paymentByUser.PaymentID == "" {
		return model.Payment{}, errs.ErrPaymentNotFound
	}
	if f.paymentByUser.UserID != userID {
		return model.Payment{}, errs.ErrPaymentNotFound
	}
	if f.paymentByUser.ExpiredAt != nil && !f.paymentByUser.ExpiredAt.After(reference) {
		return model.Payment{}, errs.ErrPaymentNotFound
	}
	return f.paymentByUser, nil
}

func (f *fakePaymentRepo) FindUserSubscriptionByPaymentID(ctx context.Context, paymentID, userID string) (model.UserSubscription, error) {
	if f.userSubByPaymentErr != nil {
		return model.UserSubscription{}, f.userSubByPaymentErr
	}
	if f.userSubByPayment.UserSubscriptionID != "" {
		return f.userSubByPayment, nil
	}
	return model.UserSubscription{}, sql.ErrNoRows
}

func (f *fakePaymentRepo) FindPremiumCoverageEndAt(ctx context.Context, userID string, reference time.Time) (*time.Time, error) {
	if f.premiumCoverageEndErr != nil {
		return nil, f.premiumCoverageEndErr
	}
	return f.premiumCoverageEnd, nil
}

func (f *fakePaymentRepo) FindCurrentPremiumSubscription(ctx context.Context, userID string, reference time.Time) (model.UserSubscription, error) {
	if f.userSubByPayment.UserSubscriptionID != "" {
		return f.userSubByPayment, nil
	}
	if f.userSubByPaymentErr != nil {
		return model.UserSubscription{}, f.userSubByPaymentErr
	}
	return model.UserSubscription{}, errs.ErrPremiumSubscriptionNotFound
}

func (f *fakePaymentRepo) ListAdminPayments(ctx context.Context, params repository.PaymentListParams) ([]repository.AdminPaymentItem, error) {
	f.listAdminParams = params
	if f.listAdminErr != nil {
		return nil, f.listAdminErr
	}
	return f.listAdminItems, nil
}

func (f *fakePaymentRepo) ListPendingPaymentNotifications(ctx context.Context, limit int) ([]repository.PendingPaymentNotification, error) {
	if f.listNotificationsErr != nil {
		return nil, f.listNotificationsErr
	}
	return f.notifications, nil
}

func (f *fakePaymentRepo) AttachPaymentProofDocument(ctx context.Context, paymentID, userID, documentID string) error {
	f.attachProofArgs.paymentID = paymentID
	f.attachProofArgs.userID = userID
	f.attachProofArgs.documentID = documentID
	return f.attachProofErr
}

func (f *fakePaymentRepo) MarkPaymentNotificationSent(ctx context.Context, paymentID string, notifiedAt time.Time) error {
	f.markSentPaymentID = paymentID
	f.markSentAt = notifiedAt
	return f.markSentErr
}

func (f *fakePaymentRepo) MarkPaymentSuccess(ctx context.Context, params repository.MarkPaymentSuccessParams) (model.Payment, model.UserSubscription, error) {
	f.markSuccessParams = params
	if f.markSuccessErr != nil {
		return model.Payment{}, model.UserSubscription{}, f.markSuccessErr
	}
	if f.markSuccessOutput.PaymentID != "" {
		return f.markSuccessOutput, f.markSuccessUserSub, nil
	}
	payment := f.paymentByID
	payment.Status = model.PaymentStatusSuccess
	payment.PaidAt = ptrTime(params.StartDate)
	payment.VerifiedBy = &params.VerifiedBy
	payment.VerifiedAt = ptrTime(params.StartDate)
	payment.UpdatedAt = params.StartDate

	subscription := model.UserSubscription{
		UserSubscriptionID:     "user-sub-1",
		UserID:                 payment.UserID,
		SubscriptionID:         payment.SubscriptionID,
		SourcePaymentID:        payment.PaymentID,
		PackageNameSnapshot:    payment.PackageNameSnapshot,
		DurationMonthsSnapshot: payment.DurationMonthsSnapshot,
		PriceAmountSnapshot:    payment.PriceAmountSnapshot,
		StartDate:              params.StartDate,
		EndDate:                params.StartDate.AddDate(0, payment.DurationMonthsSnapshot, 0),
		CreatedAt:              params.StartDate,
	}
	return payment, subscription, nil
}

func (f *fakePaymentRepo) MarkPaymentFailed(ctx context.Context, params repository.MarkPaymentFailedParams) (model.Payment, error) {
	f.markFailedParams = params
	if f.markFailedErr != nil {
		return model.Payment{}, f.markFailedErr
	}
	if f.markFailedOutput.PaymentID != "" {
		return f.markFailedOutput, nil
	}
	return model.Payment{PaymentID: params.PaymentID, Status: model.PaymentStatusFailed}, nil
}

type fakeDocumentStorage struct {
	stored service.StoredObject
	err    error
}

func (f *fakeDocumentStorage) Upload(ctx context.Context, input service.UploadInput) (service.StoredObject, error) {
	if f.err != nil {
		return service.StoredObject{}, f.err
	}
	return f.stored, nil
}

type fakePaymentSender struct {
	to      string
	subject string
	body    string
	err     error
}

func (f *fakePaymentSender) Send(ctx context.Context, to, subject, body string) error {
	f.to = to
	f.subject = subject
	f.body = body
	return f.err
}

func ptrTime(t time.Time) *time.Time {
	value := t.UTC()
	return &value
}

func makeProofHeader(t *testing.T) *multipart.FileHeader {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	file, err := writer.CreateFormFile("file", "proof.pdf")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := file.Write([]byte("%PDF-1.7")); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	req := httptest.NewRequest("POST", "/", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(10 << 20); err != nil {
		t.Fatalf("parse multipart form: %v", err)
	}

	files := req.MultipartForm.File["file"]
	if len(files) == 0 {
		t.Fatal("missing multipart file header")
	}
	return files[0]
}

const USER_SUB_ID = "user-1"

func TestUpdatePaymentStatusUsesCoverageEndAtPurchaseTime(t *testing.T) {
	reference := time.Date(2026, time.April, 4, 10, 0, 0, 0, time.UTC)
	coverageEnd := time.Date(2026, time.April, 10, 10, 0, 0, 0, time.UTC)
	repo := &fakePaymentRepo{
		paymentByID: model.Payment{
			PaymentID:              "pay-1",
			TransactionID:          "PAY-20260404-100000-ABCDEF01",
			UserID:                 USER_SUB_ID,
			SubscriptionID:         "sub-1",
			PackageNameSnapshot:    "The Scholar",
			DurationMonthsSnapshot: 3,
			PriceAmountSnapshot:    299000,
			Status:                 model.PaymentStatusPending,
			CreatedAt:              reference,
		},
		premiumCoverageEnd: &coverageEnd,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", string(model.PaymentStatusSuccess), nil, nil, nil)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !repo.markSuccessParams.StartDate.Equal(coverageEnd) {
		t.Fatalf("expected start date %s, got %s", coverageEnd, repo.markSuccessParams.StartDate)
	}
	if out.PremiumActiveAt == nil || !out.PremiumActiveAt.Equal(coverageEnd) {
		t.Fatalf("expected premium active at %s, got %v", coverageEnd, out.PremiumActiveAt)
	}
}

func TestUploadProofForPaymentAttachesDocument(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{
			PaymentID:     "pay-1",
			UserID:        USER_SUB_ID,
			Status:        model.PaymentStatusPending,
			TransactionID: "TX-1",
		},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{stored: service.StoredObject{
		StoragePath: "uploads/user-1/payment_proof/proof.pdf",
		PublicURL:   "http://local/uploads/user-1/payment_proof/proof.pdf",
		SizeBytes:   8,
		MIMEType:    "application/pdf",
	}})

	header := makeProofHeader(t)
	doc, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-1", header)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if doc.DocumentType != model.DocumentTypePaymentProof {
		t.Fatalf("expected payment proof doc type, got %s", doc.DocumentType)
	}
	if repo.attachProofArgs.paymentID != "pay-1" || repo.attachProofArgs.userID != USER_SUB_ID {
		t.Fatalf("unexpected attach args: %+v", repo.attachProofArgs)
	}
}

func TestPaymentNotificationRunOnceMarksSent(t *testing.T) {
	repo := &fakePaymentRepo{
		notifications: []repository.PendingPaymentNotification{{
			PaymentID:        "pay-1",
			TransactionID:    "TX-1",
			UserID:           USER_SUB_ID,
			UserName:         "Alice",
			UserEmail:        "alice@example.com",
			PackageName:      "The Scholar",
			Amount:           299000,
			ProofDocumentURL: "http://local/proof.pdf",
			CreatedAt:        time.Date(2026, time.April, 4, 10, 0, 0, 0, time.UTC),
		}},
	}
	sender := &fakePaymentSender{}
	svc := service.NewPaymentNotificationService(repo, sender, "admin@example.com")

	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if sender.to != "admin@example.com" {
		t.Fatalf("expected recipient admin@example.com, got %s", sender.to)
	}
	if repo.markSentPaymentID != "pay-1" {
		t.Fatalf("expected mark sent payment id pay-1, got %s", repo.markSentPaymentID)
	}
	if sender.subject == "" || sender.body == "" {
		t.Fatal("expected email content to be generated")
	}
}

func TestUploadProofForPaymentRejectsFinalizedPayment(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{
			PaymentID: "pay-1",
			UserID:    USER_SUB_ID,
			Status:    model.PaymentStatusSuccess,
		},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{stored: service.StoredObject{}})

	header := makeProofHeader(t)
	_, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-1", header)
	if err != errs.ErrPaymentNotPending {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotPending, err)
	}
}

func TestUploadProofForPaymentRejectsExpiredPendingPayment(t *testing.T) {
	expired := time.Now().UTC().Add(-time.Hour)
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{
			PaymentID: "pay-1",
			UserID:    USER_SUB_ID,
			Status:    model.PaymentStatusPending,
			ExpiredAt: &expired,
			CreatedAt: expired.Add(-time.Hour),
			UpdatedAt: expired.Add(-time.Hour),
		},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{stored: service.StoredObject{}})

	header := makeProofHeader(t)
	_, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-1", header)
	if err != errs.ErrPaymentNotPending {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotPending, err)
	}
}

func TestNotificationServiceSkipsWhenNotConfigured(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentNotificationService(repo, &fakePaymentSender{}, "")
	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestCreatePaymentUsesSubscriptionSnapshotAndDefaultQris(t *testing.T) {
	t.Setenv("PAYMENT_QRIS_IMAGE_URL", "")
	repo := &fakePaymentRepo{
		activeSubByID: model.Subscription{
			SubscriptionID:      "sub-1",
			Name:                "The Scholar",
			DurationMonths:      6,
			PriceAmount:         499000,
			NormalPriceAmount:   499000,
			DiscountPriceAmount: 109000,
			Benefits:            []string{"A", "B"},
		},
	}

	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})
	out, err := svc.CreatePayment(context.Background(), USER_SUB_ID, "sub-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.Payment.PaymentID == "" || !strings.HasPrefix(out.Payment.TransactionID, "PAY-") {
		t.Fatalf("expected generated payment ids, got %+v", out.Payment)
	}
	if out.Payment.QrisImageURL != "-" {
		t.Fatalf("expected default qris '-', got %s", out.Payment.QrisImageURL)
	}
	if repo.createPaymentInput.SubscriptionID != "sub-1" || repo.createPaymentInput.UserID != USER_SUB_ID {
		t.Fatalf("unexpected create payment input: %+v", repo.createPaymentInput)
	}
	if repo.createPaymentInput.ExpiredAt == nil {
		t.Fatal("expected expired at to be set")
	}
	if repo.createPaymentInput.PriceAmountSnapshot != 109000 {
		t.Fatalf("expected discounted price snapshot 109000, got %d", repo.createPaymentInput.PriceAmountSnapshot)
	}
	if len(repo.createPaymentInput.BenefitsSnapshot) != 2 {
		t.Fatalf("expected benefits copied, got %+v", repo.createPaymentInput.BenefitsSnapshot)
	}
}

func TestListPackagesReturnsFixedPricingFromRepository(t *testing.T) {
	repo := &fakePaymentRepo{
		activeSubscriptions: []model.Subscription{{
			SubscriptionID:      "sub-1",
			Name:                "The Scholar",
			DurationMonths:      3,
			PriceAmount:         299000,
			NormalPriceAmount:   399000,
			DiscountPriceAmount: 109000,
		}},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.ListPackages(context.Background())
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 package, got %d", len(out))
	}
	if out[0].PriceAmount != 299000 {
		t.Fatalf("expected original price 299000 to remain unchanged in service output, got %d", out[0].PriceAmount)
	}
	if out[0].DiscountPriceAmount != 109000 {
		t.Fatalf("expected fixed discount price 109000, got %d", out[0].DiscountPriceAmount)
	}
}

func TestCreatePaymentRejectsBlankIdentifiers(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.CreatePayment(context.Background(), "", "sub-1")
	if err != errs.ErrInvalidInput {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
	}
}

func TestGetMyPaymentBuildsPremiumWindowFromPaidAtFallback(t *testing.T) {
	paidAt := time.Date(2026, time.April, 5, 8, 30, 0, 0, time.UTC)
	expires := paidAt.AddDate(0, 2, 0)
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{
			PaymentID:              "pay-1",
			UserID:                 USER_SUB_ID,
			Status:                 model.PaymentStatusSuccess,
			DurationMonthsSnapshot: 2,
			PaidAt:                 &paidAt,
		},
		userSubByPaymentErr: sql.ErrNoRows,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.GetMyPayment(context.Background(), USER_SUB_ID, "pay-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.PremiumActiveAt == nil || !out.PremiumActiveAt.Equal(paidAt) {
		t.Fatalf("expected premium active at %s, got %v", paidAt, out.PremiumActiveAt)
	}
	if out.PremiumExpiredAt == nil || !out.PremiumExpiredAt.Equal(expires) {
		t.Fatalf("expected premium expired at %s, got %v", expires, out.PremiumExpiredAt)
	}
}

func TestListAdminPaymentsNormalizesPagination(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.ListAdminPayments(context.Background(), "alice", "pending", -1, 500)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.listAdminParams.Limit != 100 {
		t.Fatalf("expected normalized limit 100, got %d", repo.listAdminParams.Limit)
	}
	if repo.listAdminParams.Offset != 0 {
		t.Fatalf("expected offset 0, got %d", repo.listAdminParams.Offset)
	}
	if repo.listAdminParams.Status != model.PaymentStatusPending {
		t.Fatalf("expected status pending, got %s", repo.listAdminParams.Status)
	}
	if repo.listAdminParams.Query != "alice" {
		t.Fatalf("expected query alice, got %s", repo.listAdminParams.Query)
	}
}

func TestUpdatePaymentStatusFailedTrimsOptionalValues(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})
	note := "  duplicate transfer  "
	proof := "   "

	_, err := svc.UpdatePaymentStatus(
		context.Background(),
		"admin-1",
		"pay-1",
		string(model.PaymentStatusFailed),
		nil,
		&note,
		&proof,
	)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.markFailedParams.AdminNote == nil || *repo.markFailedParams.AdminNote != "duplicate transfer" {
		t.Fatalf("expected trimmed admin note, got %+v", repo.markFailedParams.AdminNote)
	}
	if repo.markFailedParams.ProofDocumentID != nil {
		t.Fatalf("expected empty proof id to become nil, got %+v", repo.markFailedParams.ProofDocumentID)
	}
}

func TestUpdatePaymentStatusRejectAliasMapsToFailed(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(
		context.Background(),
		"admin-1",
		"pay-1",
		"reject",
		nil,
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.markFailedParams.PaymentID != "pay-1" {
		t.Fatalf("expected mark failed to be called with payment id pay-1, got %s", repo.markFailedParams.PaymentID)
	}
}

func TestBuildPaymentInstructionIncludesTransactionContext(t *testing.T) {
	instruction := service.BuildPaymentInstruction("TX-123", 299000, "IDR", "+62812")
	if !strings.Contains(instruction, "TX-123") || !strings.Contains(instruction, "+62812") {
		t.Fatalf("expected instruction to include transaction and whatsapp, got %s", instruction)
	}
}

func TestNewSMTPEmailSenderFromEnvValidation(t *testing.T) {
	t.Setenv("SMTP_HOST", "")
	_, err := service.NewSMTPEmailSenderFromEnv()
	if err == nil {
		t.Fatal("expected error when SMTP_HOST missing")
	}
}

func TestNewSMTPEmailSenderFromEnvDefaults(t *testing.T) {
	t.Setenv("SMTP_HOST", "smtp.gmail.com")
	t.Setenv("SMTP_USERNAME", "sender@example.com")
	t.Setenv("SMTP_PASSWORD", "secret")
	t.Setenv("SMTP_FROM_EMAIL", "")
	t.Setenv("SMTP_FROM_NAME", "")

	sender, err := service.NewSMTPEmailSenderFromEnv()
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if sender == nil {
		t.Fatal("expected sender")
	}
}

func TestSMTPEmailSenderRejectsMissingRecipient(t *testing.T) {
	sender := &service.SMTPEmailSender{}
	err := sender.Send(context.Background(), "", "subject", "body")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPaymentNotificationRunOnceReturnsSendError(t *testing.T) {
	repo := &fakePaymentRepo{
		notifications: []repository.PendingPaymentNotification{{
			PaymentID:        "pay-1",
			TransactionID:    "TX-1",
			UserID:           USER_SUB_ID,
			UserName:         "Alice",
			UserEmail:        "alice@example.com",
			PackageName:      "The Scholar",
			Amount:           299000,
			ProofDocumentURL: "http://local/proof.pdf",
			CreatedAt:        time.Now().UTC(),
		}},
	}
	sender := &fakePaymentSender{err: errs.ErrExternalService}
	svc := service.NewPaymentNotificationService(repo, sender, "admin@example.com")

	err := svc.RunOnce(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGetMyPaymentInvalidInput(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.GetMyPayment(context.Background(), "", "")
	if err != errs.ErrInvalidInput {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
	}
}

func TestGetMyPaymentReturnsRepoErrorWhenUserSubLookupFails(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByUser:       model.Payment{PaymentID: "pay-1", UserID: USER_SUB_ID, Status: model.PaymentStatusSuccess},
		userSubByPaymentErr: errs.ErrExternalService,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.GetMyPayment(context.Background(), USER_SUB_ID, "pay-1")
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v, got %v", errs.ErrExternalService, err)
	}
}

func TestListAdminPaymentsInvalidStatus(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.ListAdminPayments(context.Background(), "", "unknown", 1, 10)
	if err != errs.ErrInvalidPaymentStatus {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidPaymentStatus, err)
	}
}

func TestUpdatePaymentStatusInvalidInput(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(context.Background(), "", "", string(model.PaymentStatusSuccess), nil, nil, nil)
	if err != errs.ErrInvalidInput {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
	}
}

func TestUpdatePaymentStatusSuccessWithExplicitStartDate(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByID: model.Payment{
			PaymentID:              "pay-1",
			TransactionID:          "tx-1",
			UserID:                 USER_SUB_ID,
			SubscriptionID:         "sub-1",
			PackageNameSnapshot:    "The Scholar",
			DurationMonthsSnapshot: 1,
			PriceAmountSnapshot:    100,
			Status:                 model.PaymentStatusPending,
		},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})
	start := "2026-04-10"

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "success", &start, nil, nil)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.markSuccessParams.StartDate.Format("2006-01-02") != "2026-04-10" {
		t.Fatalf("unexpected start date %s", repo.markSuccessParams.StartDate.Format("2006-01-02"))
	}
}

func TestUploadProofForPaymentInvalidInput(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UploadProofForPayment(context.Background(), "", "", nil)
	if err != errs.ErrInvalidInput {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
	}
}

func TestUploadProofForPaymentAttachError(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByUser:  model.Payment{PaymentID: "pay-1", UserID: USER_SUB_ID, Status: model.PaymentStatusPending},
		attachProofErr: errs.ErrExternalService,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{stored: service.StoredObject{StoragePath: "x", PublicURL: "y", MIMEType: "application/pdf", SizeBytes: 10}})

	header := makeProofHeader(t)
	_, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-1", header)
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v, got %v", errs.ErrExternalService, err)
	}
}

func TestMain(m *testing.M) {
	os.Setenv("DOCUMENT_STORAGE_PROVIDER", "local")
	os.Setenv("DOCUMENT_STORAGE_DIR", os.TempDir())
	os.Exit(m.Run())
}

// ── ListPackages ──────────────────────────────────────────────────────────────

func TestListPackagesReturnsRepoError(t *testing.T) {
	repo := &fakePaymentRepo{activeSubsErr: errs.ErrExternalService}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.ListPackages(context.Background())
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v, got %v", errs.ErrExternalService, err)
	}
}

func TestListPackagesReturnsEmptySlice(t *testing.T) {
	repo := &fakePaymentRepo{activeSubscriptions: []model.Subscription{}}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.ListPackages(context.Background())
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("expected empty slice, got %d items", len(out))
	}
}

// ── CreatePayment ─────────────────────────────────────────────────────────────

func TestCreatePaymentSubscriptionNotFound(t *testing.T) {
	repo := &fakePaymentRepo{activeSubByIDErr: errs.ErrSubscriptionNotFound}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.CreatePayment(context.Background(), USER_SUB_ID, "sub-999")
	if err != errs.ErrSubscriptionNotFound {
		t.Fatalf("expected %v, got %v", errs.ErrSubscriptionNotFound, err)
	}
}

func TestCreatePaymentRepoCreateError(t *testing.T) {
	repo := &fakePaymentRepo{
		activeSubByID:    model.Subscription{SubscriptionID: "sub-1", Name: "Scholar", DurationMonths: 3, DiscountPriceAmount: 100},
		createPaymentErr: errs.ErrExternalService,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.CreatePayment(context.Background(), USER_SUB_ID, "sub-1")
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v, got %v", errs.ErrExternalService, err)
	}
}

func TestCreatePaymentSetsValidQrisURLFromEnv(t *testing.T) {
	t.Setenv("PAYMENT_QRIS_IMAGE_URL", "https://cdn.example.com/qris.png")
	repo := &fakePaymentRepo{
		activeSubByID: model.Subscription{SubscriptionID: "sub-1", Name: "Scholar", DurationMonths: 3, DiscountPriceAmount: 100},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.CreatePayment(context.Background(), USER_SUB_ID, "sub-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.Payment.QrisImageURL != "https://cdn.example.com/qris.png" {
		t.Fatalf("expected qris URL from env, got %s", out.Payment.QrisImageURL)
	}
}

func TestCreatePaymentSanitizesInvalidQrisScheme(t *testing.T) {
	// URIs must never be stored as the QRIS URL
	t.Setenv("PAYMENT_QRIS_IMAGE_URL", "javascript:alert(document.cookie)")
	repo := &fakePaymentRepo{
		activeSubByID: model.Subscription{SubscriptionID: "sub-1", Name: "Scholar", DurationMonths: 3, DiscountPriceAmount: 100},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.CreatePayment(context.Background(), USER_SUB_ID, "sub-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.Payment.QrisImageURL != "-" {
		t.Fatalf("expected dangerous scheme to be sanitized to '-', got %s", out.Payment.QrisImageURL)
	}
}

func TestCreatePaymentSanitizesDataURIQris(t *testing.T) {
	t.Setenv("PAYMENT_QRIS_IMAGE_URL", "data:text/html,<script>alert(1)</script>")
	repo := &fakePaymentRepo{
		activeSubByID: model.Subscription{SubscriptionID: "sub-1", Name: "Scholar", DurationMonths: 3, DiscountPriceAmount: 100},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.CreatePayment(context.Background(), USER_SUB_ID, "sub-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.Payment.QrisImageURL != "-" {
		t.Fatalf("expected data: URI sanitized to '-', got %s", out.Payment.QrisImageURL)
	}
}

func TestCreatePaymentRejectsEmptySubscriptionID(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.CreatePayment(context.Background(), USER_SUB_ID, "")
	if err != errs.ErrInvalidInput {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
	}
}

// ── GetMyPayment ──────────────────────────────────────────────────────────────

func TestGetMyPaymentPendingStatusHasNoPremiumDates(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{
			PaymentID: "pay-1",
			UserID:    USER_SUB_ID,
			Status:    model.PaymentStatusPending,
		},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.GetMyPayment(context.Background(), USER_SUB_ID, "pay-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.PremiumActiveAt != nil {
		t.Fatalf("expected nil PremiumActiveAt for pending payment, got %v", out.PremiumActiveAt)
	}
	if out.PremiumExpiredAt != nil {
		t.Fatalf("expected nil PremiumExpiredAt for pending payment, got %v", out.PremiumExpiredAt)
	}
}

func TestGetMyPaymentNotFound(t *testing.T) {
	repo := &fakePaymentRepo{paymentByUserErr: errs.ErrPaymentNotFound}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.GetMyPayment(context.Background(), USER_SUB_ID, "pay-missing")
	if err != errs.ErrPaymentNotFound {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotFound, err)
	}
}

func TestGetMyPaymentSuccessWithUserSubscription(t *testing.T) {
	start := time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 3, 0)
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{
			PaymentID: "pay-1",
			UserID:    USER_SUB_ID,
			Status:    model.PaymentStatusSuccess,
		},
		userSubByPayment: model.UserSubscription{
			UserSubscriptionID: "us-1",
			UserID:             USER_SUB_ID,
			StartDate:          start,
			EndDate:            end,
		},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.GetMyPayment(context.Background(), USER_SUB_ID, "pay-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.PremiumActiveAt == nil || !out.PremiumActiveAt.Equal(start) {
		t.Fatalf("expected premium active at %v, got %v", start, out.PremiumActiveAt)
	}
	if out.PremiumExpiredAt == nil || !out.PremiumExpiredAt.Equal(end) {
		t.Fatalf("expected premium expired at %v, got %v", end, out.PremiumExpiredAt)
	}
}

// ── UpdatePaymentStatus ───────────────────────────────────────────────────────

func TestUpdatePaymentStatusPaymentNotFoundForSuccess(t *testing.T) {
	repo := &fakePaymentRepo{paymentByIDErr: errs.ErrPaymentNotFound}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-missing", "success", nil, nil, nil)
	if err != errs.ErrPaymentNotFound {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotFound, err)
	}
}

func TestUpdatePaymentStatusMarkSuccessRepoError(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByID: model.Payment{
			PaymentID: "pay-1",
			UserID:    USER_SUB_ID,
			Status:    model.PaymentStatusPending,
		},
		markSuccessErr: errs.ErrExternalService,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "success", nil, nil, nil)
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v, got %v", errs.ErrExternalService, err)
	}
}

func TestUpdatePaymentStatusInvalidStartDateFormat(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})
	badDate := "not-a-date"

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "success", &badDate, nil, nil)
	if err != errs.ErrInvalidInput {
		t.Fatalf("expected %v for bad date format, got %v", errs.ErrInvalidInput, err)
	}
}

func TestUpdatePaymentStatusSuccessWithNoCoverage(t *testing.T) {
	before := time.Now().UTC()
	repo := &fakePaymentRepo{
		paymentByID: model.Payment{
			PaymentID:              "pay-1",
			UserID:                 USER_SUB_ID,
			SubscriptionID:         "sub-1",
			DurationMonthsSnapshot: 1,
			Status:                 model.PaymentStatusPending,
		},
		premiumCoverageEnd: nil,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "success", nil, nil, nil)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.markSuccessParams.StartDate.Before(before) {
		t.Fatalf("expected start date >= now, got %s", repo.markSuccessParams.StartDate)
	}
}

func TestUpdatePaymentStatusPendingIsInvalidUpdate(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "pending", nil, nil, nil)
	if err != errs.ErrInvalidPaymentStatus {
		t.Fatalf("expected %v when updating to 'pending', got %v", errs.ErrInvalidPaymentStatus, err)
	}
}

func TestUpdatePaymentStatusMarkFailedRepoError(t *testing.T) {
	repo := &fakePaymentRepo{markFailedErr: errs.ErrExternalService}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "failed", nil, nil, nil)
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v, got %v", errs.ErrExternalService, err)
	}
}

// ── UploadProofForPayment ─────────────────────────────────────────────────────

func TestUploadProofStorageFails(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{PaymentID: "pay-1", UserID: USER_SUB_ID, Status: model.PaymentStatusPending},
	}
	storage := &fakeDocumentStorage{err: errs.ErrExternalService}
	svc := service.NewPaymentServiceForTest(repo, storage)

	header := makeProofHeader(t)
	_, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-1", header)
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v when storage fails, got %v", errs.ErrExternalService, err)
	}
}

func TestUploadProofCreateDocumentFails(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{PaymentID: "pay-1", UserID: USER_SUB_ID, Status: model.PaymentStatusPending},
		createDocErr:  errs.ErrExternalService,
	}
	storage := &fakeDocumentStorage{stored: service.StoredObject{StoragePath: "x", PublicURL: "http://x", MIMEType: "application/pdf", SizeBytes: 10}}
	svc := service.NewPaymentServiceForTest(repo, storage)

	header := makeProofHeader(t)
	_, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-1", header)
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v when CreateDocument fails, got %v", errs.ErrExternalService, err)
	}
}

func TestUploadProofPaymentNotFound(t *testing.T) {
	repo := &fakePaymentRepo{paymentByUserErr: errs.ErrPaymentNotFound}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	header := makeProofHeader(t)
	_, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-missing", header)
	if err != errs.ErrPaymentNotFound {
		t.Fatalf("expected %v, got %v", errs.ErrPaymentNotFound, err)
	}
}

func TestUploadProofForPaymentNilFileHeader(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-1", nil)
	if err != errs.ErrInvalidInput {
		t.Fatalf("expected %v for nil header, got %v", errs.ErrInvalidInput, err)
	}
}

// ── ListAdminPayments ─────────────────────────────────────────────────────────

func TestListAdminPaymentsPage2CalculatesOffset(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.ListAdminPayments(context.Background(), "", "", 2, 10)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.listAdminParams.Offset != 10 {
		t.Fatalf("expected offset 10 for page 2 / size 10, got %d", repo.listAdminParams.Offset)
	}
	if repo.listAdminParams.Limit != 10 {
		t.Fatalf("expected limit 10, got %d", repo.listAdminParams.Limit)
	}
}

func TestListAdminPaymentsEmptyStatusPassesThrough(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.ListAdminPayments(context.Background(), "", "", 1, 20)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.listAdminParams.Status != model.PaymentStatus("") {
		t.Fatalf("expected empty status, got %s", repo.listAdminParams.Status)
	}
}

func TestListAdminPaymentsRepoError(t *testing.T) {
	repo := &fakePaymentRepo{listAdminErr: errs.ErrExternalService}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.ListAdminPayments(context.Background(), "", "", 1, 20)
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v, got %v", errs.ErrExternalService, err)
	}
}

// ── PaymentNotifier (DIP) ─────────────────────────────────────────────────────

func TestPaymentServiceAcceptsCustomNotifier(t *testing.T) {
	// Verify DIP: PaymentService works with any PaymentNotifier implementation.
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{
			PaymentID: "pay-1",
			UserID:    USER_SUB_ID,
			Status:    model.PaymentStatusPending,
		},
	}
	called := make(chan struct{}, 1)
	notifier := &recordingNotifier{onRun: func() { called <- struct{}{} }}

	svc := service.NewPaymentServiceWithNotifier(repo, &fakeDocumentStorage{stored: service.StoredObject{
		StoragePath: "x",
		PublicURL:   "http://x",
		MIMEType:    "application/pdf",
		SizeBytes:   10,
	}}, notifier)

	header := makeProofHeader(t)
	_, err := svc.UploadProofForPayment(context.Background(), USER_SUB_ID, "pay-1", header)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("expected custom notifier to be called after proof upload")
	}
}

type recordingNotifier struct {
	onRun func()
}

func (r *recordingNotifier) RunOnce(ctx context.Context) error {
	if r.onRun != nil {
		r.onRun()
	}
	return nil
}

func TestUpdatePaymentStatusSuccessWhenCoverageEndAtFails(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByID: model.Payment{
			PaymentID:              "pay-1",
			UserID:                 USER_SUB_ID,
			SubscriptionID:         "sub-1",
			DurationMonthsSnapshot: 1,
			Status:                 model.PaymentStatusPending,
		},
		premiumCoverageEndErr: errs.ErrExternalService,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "success", nil, nil, nil)
	if err != errs.ErrExternalService {
		t.Fatalf("expected %v when FindPremiumCoverageEndAt fails, got %v", errs.ErrExternalService, err)
	}
}

func TestUpdatePaymentStatusSuccessWithRFC3339StartDate(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByID: model.Payment{
			PaymentID:              "pay-1",
			UserID:                 USER_SUB_ID,
			SubscriptionID:         "sub-1",
			DurationMonthsSnapshot: 1,
			PriceAmountSnapshot:    100,
			Status:                 model.PaymentStatusPending,
		},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})
	start := "2026-05-01T08:00:00Z"

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "success", &start, nil, nil)
	if err != nil {
		t.Fatalf("expected nil error for RFC3339 start date, got %v", err)
	}
	if repo.markSuccessParams.StartDate.UTC().Format(time.RFC3339) != "2026-05-01T08:00:00Z" {
		t.Fatalf("unexpected start date: %s", repo.markSuccessParams.StartDate.UTC().Format(time.RFC3339))
	}
}

func TestGetMyPaymentSuccessNoPaidAtAndNoUserSub(t *testing.T) {
	// When status is success but PaidAt is nil and no user subscription exists, premium dates should not be set.
	repo := &fakePaymentRepo{
		paymentByUser: model.Payment{
			PaymentID: "pay-1",
			UserID:    USER_SUB_ID,
			Status:    model.PaymentStatusSuccess,
			PaidAt:    nil,
		},
		userSubByPaymentErr: sql.ErrNoRows,
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	out, err := svc.GetMyPayment(context.Background(), USER_SUB_ID, "pay-1")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if out.PremiumActiveAt != nil {
		t.Fatalf("expected nil PremiumActiveAt when PaidAt is nil, got %v", out.PremiumActiveAt)
	}
}

func TestListAdminPaymentsDefaultPageSize(t *testing.T) {
	repo := &fakePaymentRepo{}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.ListAdminPayments(context.Background(), "", "", 1, 0)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if repo.listAdminParams.Limit != 20 {
		t.Fatalf("expected default limit 20 for zero pageSize, got %d", repo.listAdminParams.Limit)
	}
}

// ── PaymentNotificationService RunOnce error paths ────────────────────────────

func TestPaymentNotificationRunOnceFetchError(t *testing.T) {
	repo := &fakePaymentRepo{listNotificationsErr: errors.New("db down")}
	svc := service.NewPaymentNotificationService(repo, &fakePaymentSender{}, "admin@example.com")

	err := svc.RunOnce(context.Background())
	if err == nil {
		t.Fatal("expected error from RunOnce when fetch fails")
	}
}

func TestPaymentNotificationRunOnceMarkSentError(t *testing.T) {
	repo := &fakePaymentRepo{
		notifications: []repository.PendingPaymentNotification{{
			PaymentID:        "pay-1",
			TransactionID:    "TX-1",
			UserID:           USER_SUB_ID,
			UserName:         "Alice",
			UserEmail:        "alice@example.com",
			PackageName:      "The Scholar",
			Amount:           299000,
			ProofDocumentURL: "http://local/proof.pdf",
			CreatedAt:        time.Now().UTC(),
		}},
		markSentErr: errors.New("db down"),
	}
	svc := service.NewPaymentNotificationService(repo, &fakePaymentSender{}, "admin@example.com")

	err := svc.RunOnce(context.Background())
	if err == nil {
		t.Fatal("expected error from RunOnce when mark sent fails")
	}
}

// ── UpdatePaymentStatus invalid status string ─────────────────────────────────

func TestUpdatePaymentStatusInvalidStatusStringService(t *testing.T) {
	repo := &fakePaymentRepo{
		paymentByID: model.Payment{
			PaymentID: "pay-1",
			UserID:    USER_SUB_ID,
			Status:    model.PaymentStatusPending,
		},
	}
	svc := service.NewPaymentServiceForTest(repo, &fakeDocumentStorage{})

	_, err := svc.UpdatePaymentStatus(context.Background(), "admin-1", "pay-1", "bogus", nil, nil, nil)
	if !errors.Is(err, errs.ErrInvalidPaymentStatus) {
		t.Fatalf("expected %v for unknown status string, got %v", errs.ErrInvalidPaymentStatus, err)
	}
}

// ── NewSMTPEmailSenderFromEnv invalid port ────────────────────────────────────

func TestNewSMTPEmailSenderInvalidPortService(t *testing.T) {
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "notaport")
	t.Setenv("SMTP_USERNAME", "sender@example.com")
	t.Setenv("SMTP_PASSWORD", "")
	t.Setenv("SMTP_FROM_EMAIL", "")
	t.Setenv("SMTP_FROM_NAME", "")

	_, err := service.NewSMTPEmailSenderFromEnv()
	if err == nil {
		t.Fatal("expected error for invalid SMTP_PORT value")
	}
}

// ── NewSMTPEmailSenderFromEnv custom valid port ───────────────────────────────

func TestNewSMTPEmailSenderCustomPortService(t *testing.T) {
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "465")
	t.Setenv("SMTP_USERNAME", "sender@example.com")
	t.Setenv("SMTP_PASSWORD", "secret")
	t.Setenv("SMTP_FROM_EMAIL", "")
	t.Setenv("SMTP_FROM_NAME", "")

	sender, err := service.NewSMTPEmailSenderFromEnv()
	if err != nil {
		t.Fatalf("expected nil error for valid custom port 465, got %v", err)
	}
	if sender == nil {
		t.Fatal("expected non-nil sender")
	}
}

// ── NewSMTPEmailSenderFromEnv missing FROM_EMAIL and USERNAME ─────────────────

func TestNewSMTPEmailSenderMissingEmailAndUsernameService(t *testing.T) {
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_FROM_EMAIL", "")
	t.Setenv("SMTP_PASSWORD", "")
	t.Setenv("SMTP_FROM_NAME", "")

	_, err := service.NewSMTPEmailSenderFromEnv()
	if err == nil {
		t.Fatal("expected error when both SMTP_FROM_EMAIL and SMTP_USERNAME are empty")
	}
}
