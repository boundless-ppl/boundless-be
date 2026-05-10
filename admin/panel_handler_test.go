package admin

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"boundless-be/repository"
	"boundless-be/service"

	"github.com/gin-gonic/gin"
)

// failingResponseWriter is an http.ResponseWriter whose Write always errors, used to trigger template execution failures.
type failingResponseWriter struct {
	header http.Header
}

func (f *failingResponseWriter) Header() http.Header { return f.header }
func (f *failingResponseWriter) Write(_ []byte) (int, error) {
	return 0, fmt.Errorf("mock write error")
}
func (f *failingResponseWriter) WriteHeader(_ int) {}

// ── mock service ──────────────────────────────────────────────────────────────

type mockPaymentPanelService struct {
	listResult       service.AdminListPaymentsOutput
	listErr          error
	updateErr        error
	updateCalled     bool
	updatedPaymentID string
	updatedStatus    string
}

func (m *mockPaymentPanelService) ListAdminPayments(_ context.Context, _, _ string, _, _ int) (service.AdminListPaymentsOutput, error) {
	return m.listResult, m.listErr
}

func (m *mockPaymentPanelService) UpdatePaymentStatus(_ context.Context, _, paymentID, status string, _, _, _ *string) (service.AdminUpdatePaymentStatusOutput, error) {
	m.updateCalled = true
	m.updatedPaymentID = paymentID
	m.updatedStatus = status
	return service.AdminUpdatePaymentStatusOutput{}, m.updateErr
}

// ── test helpers ──────────────────────────────────────────────────────────────

func newAuthenticatedHandler(svc *mockPaymentPanelService) *paymentPanelHandler {
	return newPaymentPanelHandler(svc, func(*gin.Context) (string, bool) {
		return "admin-user-id", true
	})
}

func newUnauthenticatedHandler(svc *mockPaymentPanelService) *paymentPanelHandler {
	return newPaymentPanelHandler(svc, func(*gin.Context) (string, bool) {
		return "", false
	})
}

func ginTestContext(method, path, body string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	ctx.Request = req
	return ctx, rec
}

func validCSRFPair(t *testing.T) (token string, addCookie func(*http.Request)) {
	t.Helper()
	tok, err := generateCSRFToken()
	if err != nil {
		t.Fatalf("generateCSRFToken: %v", err)
	}
	return tok, func(req *http.Request) {
		req.AddCookie(&http.Cookie{Name: adminCSRFCookieName, Value: tok})
	}
}

// ── handleStatusPanel ─────────────────────────────────────────────────────────

func TestHandleStatusPanelRedirectsWhenUnauthenticated(t *testing.T) {
	h := newUnauthenticatedHandler(&mockPaymentPanelService{})
	ctx, rec := ginTestContext("GET", "/goadmin/payment-panel/status", "")

	h.handleStatusPanel(ctx)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Location"), "login") {
		t.Fatalf("expected redirect to login, got %s", rec.Header().Get("Location"))
	}
}

func TestHandleStatusPanelRendersForAuthenticatedAdmin(t *testing.T) {
	svc := &mockPaymentPanelService{listResult: service.AdminListPaymentsOutput{}}
	h := newAuthenticatedHandler(svc)
	ctx, rec := ginTestContext("GET", "/goadmin/payment-panel/status", "")

	h.handleStatusPanel(ctx)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Payment Status Panel") {
		t.Fatalf("expected panel title in body, first 300 chars")
	}
}

func TestHandleStatusPanelSetsCSRFCookie(t *testing.T) {
	svc := &mockPaymentPanelService{listResult: service.AdminListPaymentsOutput{}}
	h := newAuthenticatedHandler(svc)
	ctx, rec := ginTestContext("GET", "/goadmin/payment-panel/status", "")

	h.handleStatusPanel(ctx)

	found := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == adminCSRFCookieName {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected CSRF cookie in response")
	}
}

func TestHandleStatusPanelReturns500OnServiceError(t *testing.T) {
	svc := &mockPaymentPanelService{listErr: fmt.Errorf("db error")}
	h := newAuthenticatedHandler(svc)
	ctx, rec := ginTestContext("GET", "/goadmin/payment-panel/status", "")

	h.handleStatusPanel(ctx)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestHandleStatusPanelReturns500OnCSRFError(t *testing.T) {
	svc := &mockPaymentPanelService{}
	h := newAuthenticatedHandler(svc)
	ctx, rec := ginTestContext("GET", "/goadmin/payment-panel/status", "")

	old := randReader
	randReader = iotest.ErrReader(errors.New("rand fail"))
	defer func() { randReader = old }()

	h.handleStatusPanel(ctx)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on CSRF generation error, got %d", rec.Code)
	}
}

func TestHandleStatusPanelAppliesSecurityHeaders(t *testing.T) {
	svc := &mockPaymentPanelService{listResult: service.AdminListPaymentsOutput{}}
	h := newAuthenticatedHandler(svc)
	ctx, rec := ginTestContext("GET", "/goadmin/payment-panel/status", "")

	h.handleStatusPanel(ctx)

	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("expected X-Frame-Options: DENY")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("expected X-Content-Type-Options: nosniff")
	}
}

// ── handleStatusUpdate ────────────────────────────────────────────────────────

func TestHandleStatusUpdateRedirectsWhenUnauthenticated(t *testing.T) {
	h := newUnauthenticatedHandler(&mockPaymentPanelService{})
	ctx, rec := ginTestContext("POST", "/goadmin/payment-panel/status",
		"payment_id=11111111-1111-1111-1111-111111111111&status=success&csrf_token=x")

	h.handleStatusUpdate(ctx)

	if ctx.Writer.Status() != http.StatusFound {
		t.Fatalf("expected writer status 302, got %d", ctx.Writer.Status())
	}
	if !strings.Contains(rec.Header().Get("Location"), "login") {
		t.Fatalf("expected redirect to login page, got %s", rec.Header().Get("Location"))
	}
}

func TestHandleStatusUpdateRejectsMissingCSRF(t *testing.T) {
	h := newAuthenticatedHandler(&mockPaymentPanelService{})
	ctx, rec := ginTestContext("POST", "/goadmin/payment-panel/status",
		"payment_id=11111111-1111-1111-1111-111111111111&status=success")

	h.handleStatusUpdate(ctx)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestHandleStatusUpdateRejectsMismatchedCSRF(t *testing.T) {
	h := newAuthenticatedHandler(&mockPaymentPanelService{})
	tok, _ := validCSRFPair(t)
	differentTok, _ := generateCSRFToken()
	body := "payment_id=11111111-1111-1111-1111-111111111111&status=success&csrf_token=" + tok
	ctx, rec := ginTestContext("POST", "/goadmin/payment-panel/status", body)
	ctx.Request.AddCookie(&http.Cookie{Name: adminCSRFCookieName, Value: differentTok})

	h.handleStatusUpdate(ctx)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on CSRF mismatch, got %d", rec.Code)
	}
}

func TestHandleStatusUpdateRejectsInvalidPaymentID(t *testing.T) {
	h := newAuthenticatedHandler(&mockPaymentPanelService{})
	tok, addCookie := validCSRFPair(t)
	body := "payment_id=not-a-uuid&status=success&csrf_token=" + tok
	ctx, rec := ginTestContext("POST", "/goadmin/payment-panel/status", body)
	addCookie(ctx.Request)

	h.handleStatusUpdate(ctx)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestHandleStatusUpdateRejectsInvalidStatus(t *testing.T) {
	h := newAuthenticatedHandler(&mockPaymentPanelService{})
	tok, addCookie := validCSRFPair(t)
	body := "payment_id=11111111-1111-1111-1111-111111111111&status=approved&csrf_token=" + tok
	ctx, rec := ginTestContext("POST", "/goadmin/payment-panel/status", body)
	addCookie(ctx.Request)

	h.handleStatusUpdate(ctx)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid status, got %d", rec.Code)
	}
}

func TestHandleStatusUpdateSuccessRedirects(t *testing.T) {
	svc := &mockPaymentPanelService{}
	h := newAuthenticatedHandler(svc)
	tok, addCookie := validCSRFPair(t)
	body := "payment_id=11111111-1111-1111-1111-111111111111&status=success&csrf_token=" + tok
	ctx, rec := ginTestContext("POST", "/goadmin/payment-panel/status", body)
	addCookie(ctx.Request)

	h.handleStatusUpdate(ctx)

	if ctx.Writer.Status() != http.StatusFound {
		t.Fatalf("expected writer status 302, got %d", ctx.Writer.Status())
	}
	if !strings.Contains(rec.Header().Get("Location"), "payment-panel") {
		t.Fatalf("expected redirect to payment panel, got %s", rec.Header().Get("Location"))
	}
	if !svc.updateCalled {
		t.Fatal("expected UpdatePaymentStatus to be called")
	}
	if svc.updatedPaymentID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected payment id: %s", svc.updatedPaymentID)
	}
	if svc.updatedStatus != "success" {
		t.Fatalf("unexpected status: %s", svc.updatedStatus)
	}
}

func TestHandleStatusUpdateSuccessWithFailedStatus(t *testing.T) {
	svc := &mockPaymentPanelService{}
	h := newAuthenticatedHandler(svc)
	tok, addCookie := validCSRFPair(t)
	body := "payment_id=22222222-2222-2222-2222-222222222222&status=failed&csrf_token=" + tok
	ctx, rec := ginTestContext("POST", "/goadmin/payment-panel/status", body)
	addCookie(ctx.Request)

	h.handleStatusUpdate(ctx)

	if ctx.Writer.Status() != http.StatusFound {
		t.Fatalf("expected writer status 302, got %d", ctx.Writer.Status())
	}
	_ = rec // recorder used for header assertions in other tests
	if svc.updatedStatus != "failed" {
		t.Fatalf("expected status failed, got %s", svc.updatedStatus)
	}
}

func TestHandleStatusUpdateReturns400OnServiceError(t *testing.T) {
	svc := &mockPaymentPanelService{updateErr: fmt.Errorf("service unavailable")}
	h := newAuthenticatedHandler(svc)
	tok, addCookie := validCSRFPair(t)
	body := "payment_id=11111111-1111-1111-1111-111111111111&status=success&csrf_token=" + tok
	ctx, rec := ginTestContext("POST", "/goadmin/payment-panel/status", body)
	addCookie(ctx.Request)

	h.handleStatusUpdate(ctx)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on service error, got %d", rec.Code)
	}
}

// ── buildPanelItems ───────────────────────────────────────────────────────────

func TestBuildPanelItemsEmpty(t *testing.T) {
	if items := buildPanelItems(nil); len(items) != 0 {
		t.Fatalf("expected 0 items, got %d", len(items))
	}
}

func TestBuildPanelItemsFiltersJavaScriptProofURL(t *testing.T) {
	jsURL := "javascript:alert(1)"
	rows := []repository.AdminPaymentItem{
		{PaymentID: "pay-1", ProofDocumentURL: &jsURL, TransactionAt: time.Now()},
	}
	items := buildPanelItems(rows)
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].ProofDocumentURL != nil {
		t.Fatal("expected javascript: URL to be filtered out")
	}
}

func TestBuildPanelItemsFiltersDataURIProofURL(t *testing.T) {
	dataURL := "data:text/html,<script>alert(1)</script>"
	rows := []repository.AdminPaymentItem{
		{PaymentID: "pay-1", ProofDocumentURL: &dataURL, TransactionAt: time.Now()},
	}
	items := buildPanelItems(rows)
	if items[0].ProofDocumentURL != nil {
		t.Fatal("expected data: URL to be filtered out")
	}
}

func TestBuildPanelItemsKeepsHTTPSProofURL(t *testing.T) {
	httpsURL := "https://storage.example.com/proof.pdf"
	rows := []repository.AdminPaymentItem{
		{PaymentID: "pay-1", ProofDocumentURL: &httpsURL, TransactionAt: time.Now()},
	}
	items := buildPanelItems(rows)
	if items[0].ProofDocumentURL == nil || *items[0].ProofDocumentURL != httpsURL {
		t.Fatalf("expected https URL to be kept, got %v", items[0].ProofDocumentURL)
	}
}

func TestBuildPanelItemsKeepsHTTPProofURL(t *testing.T) {
	httpURL := "http://localhost/uploads/proof.pdf"
	rows := []repository.AdminPaymentItem{
		{PaymentID: "pay-1", ProofDocumentURL: &httpURL, TransactionAt: time.Now()},
	}
	items := buildPanelItems(rows)
	if items[0].ProofDocumentURL == nil {
		t.Fatal("expected http URL to be kept")
	}
}

func TestBuildPanelItemsNilProofURLRemainsNil(t *testing.T) {
	rows := []repository.AdminPaymentItem{
		{PaymentID: "pay-1", TransactionAt: time.Now()},
	}
	items := buildPanelItems(rows)
	if items[0].ProofDocumentURL != nil {
		t.Fatal("expected nil proof URL to remain nil")
	}
}

func TestBuildPanelItemsMarksExpiredPayment(t *testing.T) {
	expired := time.Now().UTC().Add(-time.Hour)
	rows := []repository.AdminPaymentItem{
		{PaymentID: "pay-1", ExpiredAt: expired, TransactionAt: time.Now()},
	}
	items := buildPanelItems(rows)
	if !items[0].IsExpired {
		t.Fatal("expected payment to be marked expired")
	}
	if items[0].ExpiryStatus != "Sudah Expired" {
		t.Fatalf("unexpected expiry status: %s", items[0].ExpiryStatus)
	}
}

func TestBuildPanelItemsMarksNotExpiredPayment(t *testing.T) {
	future := time.Now().UTC().Add(time.Hour)
	rows := []repository.AdminPaymentItem{
		{PaymentID: "pay-1", ExpiredAt: future, TransactionAt: time.Now()},
	}
	items := buildPanelItems(rows)
	if items[0].IsExpired {
		t.Fatal("expected payment to NOT be marked expired")
	}
	if items[0].ExpiryStatus != "Belum Expired" {
		t.Fatalf("unexpected expiry status: %s", items[0].ExpiryStatus)
	}
}

func TestBuildPanelItemsNoExpiredAtLabel(t *testing.T) {
	rows := []repository.AdminPaymentItem{
		{PaymentID: "pay-1", TransactionAt: time.Now()},
	}
	items := buildPanelItems(rows)
	if items[0].ExpiredAt != "-" {
		t.Fatalf("expected '-' for zero ExpiredAt, got %s", items[0].ExpiredAt)
	}
	if items[0].ExpiryStatus != "Belum ada batas expiry" {
		t.Fatalf("unexpected expiry status: %s", items[0].ExpiryStatus)
	}
}

func TestBuildPanelItemsCopiesAllFields(t *testing.T) {
	proofID := "doc-99"
	rows := []repository.AdminPaymentItem{
		{
			PaymentID:       "pay-x",
			TransactionID:   "TX-x",
			UserName:        "Alice",
			UserEmail:       "alice@example.com",
			PackageName:     "Scholar",
			Amount:          299000,
			TransactionAt:   time.Now(),
			ProofDocumentID: &proofID,
		},
	}
	items := buildPanelItems(rows)
	if items[0].UserName != "Alice" || items[0].Amount != 299000 {
		t.Fatalf("expected fields copied correctly, got %+v", items[0])
	}
	if items[0].ProofDocumentID == nil || *items[0].ProofDocumentID != "doc-99" {
		t.Fatal("expected ProofDocumentID to be copied")
	}
}

// ── deletePendingPaymentsByIDs ────────────────────────────────────────────────

func TestDeletePendingPaymentsByIDsSkipsBlankIDs(t *testing.T) {
	if err := deletePendingPaymentsByIDs(nil, []string{"", "  "}); err != nil {
		t.Fatalf("expected no error for blank ids, got %v", err)
	}
}

func TestDeletePendingPaymentsByIDsSkipsEmptySlice(t *testing.T) {
	if err := deletePendingPaymentsByIDs(nil, []string{}); err != nil {
		t.Fatalf("expected no error for empty slice, got %v", err)
	}
}

func TestDeletePendingPaymentsByIDsRejectsNonUUID(t *testing.T) {
	if err := deletePendingPaymentsByIDs(nil, []string{"not-a-uuid"}); err == nil {
		t.Fatal("expected error for non-UUID payment id")
	}
}

func TestDeletePendingPaymentsByIDsRejectsPartialUUID(t *testing.T) {
	if err := deletePendingPaymentsByIDs(nil, []string{"11111111-1111-1111-1111"}); err == nil {
		t.Fatal("expected error for partial UUID")
	}
}

// ── handleStatusPanel render failure ─────────────────────────────────────────

func TestHandleStatusPanelLogsRenderError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockPaymentPanelService{listResult: service.AdminListPaymentsOutput{}}
	h := newAuthenticatedHandler(svc)

	failW := &failingResponseWriter{header: make(http.Header)}
	ctx, _ := gin.CreateTestContext(failW)
	ctx.Request = httptest.NewRequest("GET", "/goadmin/payment-panel/status", nil)

	var logBuf strings.Builder
	log.SetOutput(&logBuf)
	defer log.SetOutput(os.Stderr)

	h.handleStatusPanel(ctx)

	if !strings.Contains(logBuf.String(), "admin payment panel render failed") {
		t.Fatalf("expected 'admin payment panel render failed' in log output, got: %s", logBuf.String())
	}
}
