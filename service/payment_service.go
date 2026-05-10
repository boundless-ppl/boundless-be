package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"net/url"
	"os"
	"strings"
	"time"

	"boundless-be/errs"
	"boundless-be/model"
	"boundless-be/monitoring"
	"boundless-be/repository"

	"github.com/google/uuid"
)

const (
	defaultPaymentChannel = "qris_manual"
)

// DIP.
type PaymentNotifier interface {
	RunOnce(ctx context.Context) error
}

type PaymentService struct {
	repo     repository.PaymentRepository
	storage  DocumentStorage
	notifier PaymentNotifier // nil when notifications are not configured
}

type CreatePaymentOutput struct {
	Payment model.Payment
}

type PaymentDetailOutput struct {
	Payment          model.Payment
	PremiumActiveAt  *time.Time
	PremiumExpiredAt *time.Time
}

type AdminListPaymentsOutput struct {
	Items []repository.AdminPaymentItem
}

type AdminUpdatePaymentStatusOutput struct {
	Payment          model.Payment
	PremiumActiveAt  *time.Time
	PremiumExpiredAt *time.Time
}

func NewPaymentService(repo repository.PaymentRepository) *PaymentService {
	return &PaymentService{
		repo:     repo,
		storage:  mustBuildDocumentStorage(),
		notifier: buildPaymentNotifierFromEnv(repo),
	}
}

func NewPaymentServiceWithDeps(repo repository.PaymentRepository, storage DocumentStorage) *PaymentService {
	if storage == nil {
		storage = mustBuildDocumentStorage()
	}
	return &PaymentService{
		repo:     repo,
		storage:  storage,
		notifier: nil, // no notifier in test builds; use NewPaymentServiceWithNotifier to inject one
	}
}

// Satisfies DIP: callers depend on the PaymentNotifier interface, not the concrete PaymentNotificationService.
func NewPaymentServiceWithNotifier(repo repository.PaymentRepository, storage DocumentStorage, notifier PaymentNotifier) *PaymentService {
	if storage == nil {
		storage = mustBuildDocumentStorage()
	}
	return &PaymentService{
		repo:     repo,
		storage:  storage,
		notifier: notifier,
	}
}

func (s *PaymentService) ListPackages(ctx context.Context) ([]model.Subscription, error) {
	packages, err := s.repo.ListActiveSubscriptions(ctx)
	if err != nil {
		return nil, err
	}

	return packages, nil
}

func (s *PaymentService) CreatePayment(ctx context.Context, userID, subscriptionID string) (CreatePaymentOutput, error) {
	startedAt := time.Now()
	var createdPayment model.Payment
	var resultErr error
	defer func() {
		monitoring.TrackPaymentLifecycle(
			createdPayment.PaymentID,
			subscriptionID,
			"",
			string(createdPayment.Status),
			createdPayment.PriceAmountSnapshot,
			"user",
			startedAt,
			resultErr,
		)
	}()

	if strings.TrimSpace(userID) == "" || strings.TrimSpace(subscriptionID) == "" {
		resultErr = errs.ErrInvalidInput
		return CreatePaymentOutput{}, resultErr
	}

	subscription, err := s.repo.FindActiveSubscriptionByID(ctx, subscriptionID)
	if err != nil {
		resultErr = err
		return CreatePaymentOutput{}, resultErr
	}

	now := time.Now().UTC()
	expiredAt := now.Add(24 * time.Hour)
	payment := model.Payment{
		PaymentID:              uuid.NewString(),
		TransactionID:          generateTransactionID(now),
		UserID:                 userID,
		SubscriptionID:         subscription.SubscriptionID,
		PackageNameSnapshot:    subscription.Name,
		DurationMonthsSnapshot: subscription.DurationMonths,
		PriceAmountSnapshot:    subscription.DiscountPriceAmount,
		NormalPriceSnapshot:    &subscription.NormalPriceAmount,
		DiscountPriceSnapshot:  &subscription.DiscountPriceAmount,
		BenefitsSnapshot:       cloneBenefits(subscription.Benefits),
		PaymentChannel:         defaultPaymentChannel,
		QrisImageURL:           sanitizeQRISURL(os.Getenv("PAYMENT_QRIS_IMAGE_URL")),
		Status:                 model.PaymentStatusPending,
		ExpiredAt:              &expiredAt,
		CreatedAt:              now,
		UpdatedAt:              now,
	}

	created, err := s.repo.CreatePayment(ctx, payment)
	if err != nil {
		resultErr = err
		return CreatePaymentOutput{}, resultErr
	}
	createdPayment = created

	return CreatePaymentOutput{Payment: created}, resultErr
}

func (s *PaymentService) GetMyPayment(ctx context.Context, userID, paymentID string) (PaymentDetailOutput, error) {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(paymentID) == "" {
		return PaymentDetailOutput{}, errs.ErrInvalidInput
	}

	payment, err := s.repo.FindPaymentByIDAndUser(ctx, paymentID, userID)
	if err != nil {
		return PaymentDetailOutput{}, err
	}

	output := PaymentDetailOutput{Payment: payment}
	if payment.Status == model.PaymentStatusSuccess {
		userSub, err := s.repo.FindUserSubscriptionByPaymentID(ctx, payment.PaymentID, userID)
		if err == nil {
			activeAt := userSub.StartDate.UTC()
			expiredAt := userSub.EndDate.UTC()
			output.PremiumActiveAt = &activeAt
			output.PremiumExpiredAt = &expiredAt
		} else if !errors.Is(err, sql.ErrNoRows) {
			return PaymentDetailOutput{}, err
		} else if payment.PaidAt != nil {
			activeAt := payment.PaidAt.UTC()
			expiredAt := activeAt.AddDate(0, payment.DurationMonthsSnapshot, 0)
			output.PremiumActiveAt = &activeAt
			output.PremiumExpiredAt = &expiredAt
		}
	}

	return output, nil
}

func (s *PaymentService) ListAdminPayments(ctx context.Context, query, status string, page, pageSize int) (AdminListPaymentsOutput, error) {
	statusValue, err := parseOptionalStatus(status)
	if err != nil {
		return AdminListPaymentsOutput{}, err
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	items, err := s.repo.ListAdminPayments(ctx, repository.PaymentListParams{
		Query:  strings.TrimSpace(query),
		Status: statusValue,
		Since:  time.Now().UTC().AddDate(-1, 0, 0),
		Limit:  pageSize,
		Offset: (page - 1) * pageSize,
	})
	if err != nil {
		return AdminListPaymentsOutput{}, err
	}

	return AdminListPaymentsOutput{Items: items}, nil
}

func (s *PaymentService) UpdatePaymentStatus(
	ctx context.Context,
	adminUserID string,
	paymentID string,
	status string,
	startDate *string,
	adminNote *string,
	proofDocumentID *string,
) (AdminUpdatePaymentStatusOutput, error) {
	startedAt := time.Now()
	var fromStatus string
	var toStatus string
	var paymentAmount int64
	var subID string
	var paymentIDTracked string
	var resultErr error
	defer func() {
		monitoring.TrackPaymentLifecycle(
			paymentIDTracked,
			subID,
			fromStatus,
			toStatus,
			paymentAmount,
			"admin",
			startedAt,
			resultErr,
		)
	}()

	if strings.TrimSpace(adminUserID) == "" || strings.TrimSpace(paymentID) == "" {
		resultErr = errs.ErrInvalidInput
		return AdminUpdatePaymentStatusOutput{}, resultErr
	}
	paymentIDTracked = paymentID

	currentPayment, err := s.repo.FindPaymentByID(ctx, paymentID)
	if err != nil {
		resultErr = err
		return AdminUpdatePaymentStatusOutput{}, resultErr
	}
	fromStatus = string(currentPayment.Status)
	subID = currentPayment.SubscriptionID
	paymentAmount = currentPayment.PriceAmountSnapshot

	statusValue, err := parseRequiredStatus(status)
	if err != nil {
		resultErr = err
		return AdminUpdatePaymentStatusOutput{}, resultErr
	}
	toStatus = string(statusValue)

	normalizedNote := trimPtr(adminNote)
	normalizedProofID := trimPtr(proofDocumentID)

	switch statusValue {
	case model.PaymentStatusSuccess:
		// SRP: pass the already-fetched payment so resolvePaymentStartDate does not issue a redundant FindPaymentByID query.
		startAt, err := s.resolvePaymentStartDate(ctx, currentPayment, startDate)
		if err != nil {
			resultErr = err
			return AdminUpdatePaymentStatusOutput{}, resultErr
		}

		payment, userSub, err := s.repo.MarkPaymentSuccess(ctx, repository.MarkPaymentSuccessParams{
			PaymentID:       paymentID,
			VerifiedBy:      adminUserID,
			StartDate:       startAt,
			AdminNote:       normalizedNote,
			ProofDocumentID: normalizedProofID,
		})
		if err != nil {
			resultErr = err
			return AdminUpdatePaymentStatusOutput{}, resultErr
		}

		activeAt := userSub.StartDate.UTC()
		expiredAt := userSub.EndDate.UTC()
		return AdminUpdatePaymentStatusOutput{
			Payment:          payment,
			PremiumActiveAt:  &activeAt,
			PremiumExpiredAt: &expiredAt,
		}, nil

	case model.PaymentStatusFailed:
		payment, err := s.repo.MarkPaymentFailed(ctx, repository.MarkPaymentFailedParams{
			PaymentID:       paymentID,
			VerifiedBy:      adminUserID,
			AdminNote:       normalizedNote,
			ProofDocumentID: normalizedProofID,
		})
		if err != nil {
			resultErr = err
			return AdminUpdatePaymentStatusOutput{}, resultErr
		}
		return AdminUpdatePaymentStatusOutput{Payment: payment}, nil
	}

	resultErr = errs.ErrInvalidPaymentStatus
	return AdminUpdatePaymentStatusOutput{}, resultErr
}

func (s *PaymentService) UploadProofForPayment(ctx context.Context, userID, paymentID string, file *multipart.FileHeader) (model.Document, error) {
	startedAt := time.Now()
	var uploaded model.Document
	var resultErr error
	defer func() {
		monitoring.TrackDocumentUpload(
			uploaded.DocumentID,
			string(model.DocumentTypePaymentProof),
			storageProviderName(s.storage),
			uploaded.MIMEType,
			uploaded.SizeBytes,
			startedAt,
			resultErr,
		)
	}()

	if strings.TrimSpace(userID) == "" || strings.TrimSpace(paymentID) == "" {
		resultErr = errs.ErrInvalidInput
		return model.Document{}, resultErr
	}
	if err := validateUploadHeader(file); err != nil {
		resultErr = err
		return model.Document{}, resultErr
	}

	payment, err := s.repo.FindPaymentByIDAndUser(ctx, paymentID, userID)
	if err != nil {
		resultErr = err
		return model.Document{}, resultErr
	}
	if payment.Status != model.PaymentStatusPending || (payment.ExpiredAt != nil && !payment.ExpiredAt.After(time.Now().UTC())) {
		resultErr = errs.ErrPaymentNotPending
		return model.Document{}, resultErr
	}

	stored, err := s.storage.Upload(ctx, UploadInput{
		UserID:       userID,
		DocumentType: model.DocumentTypePaymentProof,
		Header:       file,
	})
	if err != nil {
		resultErr = err
		return model.Document{}, resultErr
	}

	doc := model.Document{
		DocumentID:       uuid.NewString(),
		UserID:           payment.UserID,
		OriginalFilename: file.Filename,
		StoragePath:      stored.StoragePath,
		PublicURL:        stored.PublicURL,
		MIMEType:         stored.MIMEType,
		SizeBytes:        stored.SizeBytes,
		DocumentType:     model.DocumentTypePaymentProof,
		UploadedAt:       time.Now().UTC(),
	}

	created, err := s.repo.CreateDocument(ctx, doc)
	if err != nil {
		resultErr = err
		return model.Document{}, resultErr
	}
	uploaded = created

	if err := s.repo.AttachPaymentProofDocument(ctx, paymentID, userID, created.DocumentID); err != nil {
		resultErr = err
		return model.Document{}, resultErr
	}

	if s.notifier != nil {
		go func() {
			notifyCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			if err := s.notifier.RunOnce(notifyCtx); err != nil {
				log.Printf("payment immediate notifier failed: %v", err)
			}
		}()
	}

	return created, nil
}

func buildPaymentNotifierFromEnv(repo repository.PaymentRepository) PaymentNotifier {
	adminEmail := strings.TrimSpace(os.Getenv("PAYMENT_ADMIN_EMAIL"))
	if adminEmail == "" {
		return nil
	}

	sender, err := NewSMTPEmailSenderFromEnv()
	if err != nil {
		log.Printf("payment immediate notifier disabled: %v", err)
		return nil
	}

	return NewPaymentNotificationService(repo, sender, adminEmail)
}

func (s *PaymentService) resolvePaymentStartDate(ctx context.Context, payment model.Payment, requestedStartDate *string) (time.Time, error) {
	if requestedStartDate != nil && strings.TrimSpace(*requestedStartDate) != "" {
		return parseStartDate(requestedStartDate)
	}

	coverageEnd, err := s.repo.FindPremiumCoverageEndAt(ctx, payment.UserID, payment.CreatedAt.UTC())
	if err != nil {
		return time.Time{}, err
	}
	if coverageEnd != nil {
		return coverageEnd.UTC(), nil
	}

	return time.Now().UTC(), nil
}

func BuildPaymentInstruction(transactionID string, amount int64, currency, whatsappNumber string) string {
	return fmt.Sprintf(
		"1) Transfer sesuai nominal %s %d via QRIS. 2) Simpan bukti transfer. 3) Konfirmasi ke admin via WhatsApp %s dengan mencantumkan Transaction ID %s.",
		currency,
		amount,
		whatsappNumber,
		transactionID,
	)
}

// OCP: add a new alias here without touching parseRequiredStatus.
var statusAliases = map[string]model.PaymentStatus{
	"reject":   model.PaymentStatusFailed,
	"rejected": model.PaymentStatusFailed,
}

// OCP: add a new valid status here without touching parseRequiredStatus.
var validPaymentStatuses = map[model.PaymentStatus]struct{}{
	model.PaymentStatusPending: {},
	model.PaymentStatusSuccess: {},
	model.PaymentStatusFailed:  {},
}

func parseOptionalStatus(value string) (model.PaymentStatus, error) {
	trimmed := strings.TrimSpace(strings.ToLower(value))
	if trimmed == "" {
		return model.PaymentStatus(""), nil
	}

	return parseRequiredStatus(trimmed)
}

func parseRequiredStatus(value string) (model.PaymentStatus, error) {
	trimmed := strings.TrimSpace(strings.ToLower(value))
	if alias, ok := statusAliases[trimmed]; ok {
		trimmed = string(alias)
	}
	if _, ok := validPaymentStatuses[model.PaymentStatus(trimmed)]; ok {
		return model.PaymentStatus(trimmed), nil
	}
	return model.PaymentStatus(""), errs.ErrInvalidPaymentStatus
}

func parseStartDate(startDate *string) (time.Time, error) {
	if startDate == nil || strings.TrimSpace(*startDate) == "" {
		return time.Now().UTC(), nil
	}

	trimmed := strings.TrimSpace(*startDate)
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", trimmed); err == nil {
		return t.UTC(), nil
	}

	return time.Time{}, errs.ErrInvalidInput
}

func trimPtr(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func generateTransactionID(now time.Time) string {
	suffix := strings.ToUpper(uuid.NewString()[:8])
	return "PAY-" + now.UTC().Format("20060102-150405") + "-" + suffix
}

func sanitizeQRISURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "-"
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "-"
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "-"
	}
	return raw
}

func cloneBenefits(in []string) []string {
	out := make([]string, len(in))
	copy(out, in)
	return out
}
