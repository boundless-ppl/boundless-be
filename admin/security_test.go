package admin

import (
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// ── validatePaymentStatusUpdateInput ─────────────────────────────────────────

func TestValidatePaymentStatusUpdateInputSuccess(t *testing.T) {
	paymentID := "11111111-1111-1111-1111-111111111111"
	id, status, note, err := validatePaymentStatusUpdateInput(paymentID, " success ", " ok ")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if id != paymentID {
		t.Fatalf("unexpected payment id: %s", id)
	}
	if status != "success" {
		t.Fatalf("unexpected status: %s", status)
	}
	if note == nil || *note != "ok" {
		t.Fatalf("unexpected note: %#v", note)
	}
}

func TestValidatePaymentStatusUpdateInputNilNoteWhenEmpty(t *testing.T) {
	_, _, note, err := validatePaymentStatusUpdateInput("11111111-1111-1111-1111-111111111111", "failed", "   ")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if note != nil {
		t.Fatalf("expected nil note for blank input, got %v", note)
	}
}

func TestValidatePaymentStatusUpdateInputRejectsInvalidID(t *testing.T) {
	if _, _, _, err := validatePaymentStatusUpdateInput("invalid", "success", ""); err == nil {
		t.Fatal("expected error for invalid payment id")
	}
}

func TestValidatePaymentStatusUpdateInputRejectsInvalidStatus(t *testing.T) {
	if _, _, _, err := validatePaymentStatusUpdateInput("11111111-1111-1111-1111-111111111111", "approved", ""); err == nil {
		t.Fatal("expected error for invalid status")
	}
}

func TestValidatePaymentStatusUpdateInputRejectsLongNote(t *testing.T) {
	longNote := strings.Repeat("a", maxAdminNoteLength+1)
	if _, _, _, err := validatePaymentStatusUpdateInput("11111111-1111-1111-1111-111111111111", "success", longNote); err == nil {
		t.Fatal("expected error for note exceeding max length")
	}
}

func TestValidatePaymentStatusUpdateInputRejectsInvalidUTF8Note(t *testing.T) {
	invalidNote := string([]byte{0xff, 0xfe})
	if _, _, _, err := validatePaymentStatusUpdateInput("11111111-1111-1111-1111-111111111111", "success", invalidNote); err == nil {
		t.Fatal("expected error for invalid UTF-8 note")
	}
}

func TestValidatePaymentStatusUpdateInputAcceptsFailedStatus(t *testing.T) {
	_, status, _, err := validatePaymentStatusUpdateInput("11111111-1111-1111-1111-111111111111", "failed", "")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if status != "failed" {
		t.Fatalf("unexpected status: %s", status)
	}
}

// ── validateAdminCSRF ─────────────────────────────────────────────────────────

func TestValidateAdminCSRFMatchingTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	token, err := generateCSRFToken()
	if err != nil {
		t.Fatalf("generateCSRFToken: %v", err)
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest("POST", "/goadmin/payment-panel/status",
		strings.NewReader("csrf_token="+token))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: adminCSRFCookieName, Value: token})
	ctx.Request = req

	if !validateAdminCSRF(ctx) {
		t.Fatal("expected CSRF validation to pass for matching tokens")
	}
}

func TestValidateAdminCSRFFailsOnMismatch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tok1, _ := generateCSRFToken()
	tok2, _ := generateCSRFToken()

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest("POST", "/goadmin/payment-panel/status",
		strings.NewReader("csrf_token="+tok1))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: adminCSRFCookieName, Value: tok2})
	ctx.Request = req

	if validateAdminCSRF(ctx) {
		t.Fatal("expected CSRF validation to fail for mismatched tokens")
	}
}

func TestValidateAdminCSRFFailsWhenCookieMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tok, _ := generateCSRFToken()

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest("POST", "/goadmin/payment-panel/status",
		strings.NewReader("csrf_token="+tok))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ctx.Request = req

	if validateAdminCSRF(ctx) {
		t.Fatal("expected false when CSRF cookie is missing")
	}
}

func TestValidateAdminCSRFFailsWhenFormTokenEmpty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tok, _ := generateCSRFToken()

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest("POST", "/goadmin/payment-panel/status",
		strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: adminCSRFCookieName, Value: tok})
	ctx.Request = req

	if validateAdminCSRF(ctx) {
		t.Fatal("expected false when form CSRF token is empty")
	}
}

func TestValidateAdminCSRFFailsForMalformedToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	malformed := "!!!not-valid-base64url!!!"

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest("POST", "/goadmin/payment-panel/status",
		strings.NewReader("csrf_token="+malformed))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: adminCSRFCookieName, Value: malformed})
	ctx.Request = req

	if validateAdminCSRF(ctx) {
		t.Fatal("expected false for malformed token")
	}
}

// ── validateCSRFTokenFormat ───────────────────────────────────────────────────

func TestValidateCSRFTokenFormatAcceptsGeneratedToken(t *testing.T) {
	token, err := generateCSRFToken()
	if err != nil {
		t.Fatalf("generateCSRFToken: %v", err)
	}
	if !validateCSRFTokenFormat(token) {
		t.Fatalf("expected generated token (len=%d) to pass format check", len(token))
	}
}

func TestValidateCSRFTokenFormatRejectsTooShort(t *testing.T) {
	if validateCSRFTokenFormat("short") {
		t.Fatal("expected short token to fail format check")
	}
}

func TestValidateCSRFTokenFormatRejectsTooLong(t *testing.T) {
	long := strings.Repeat("a", csrfTokenExpectedLength+1)
	if validateCSRFTokenFormat(long) {
		t.Fatal("expected token longer than expected length to fail")
	}
}

func TestValidateCSRFTokenFormatRejectsEmpty(t *testing.T) {
	if validateCSRFTokenFormat("") {
		t.Fatal("expected empty string to fail format check")
	}
}

func TestValidateCSRFTokenFormatRejectsInvalidChars(t *testing.T) {
	// Correct length but contains '!' which is not a base64url char.
	bad := strings.Repeat("a", csrfTokenExpectedLength-1) + "!"
	if validateCSRFTokenFormat(bad) {
		t.Fatal("expected token with invalid chars to fail format check")
	}
}

func TestValidateCSRFTokenFormatRejectsPaddedBase64(t *testing.T) {
	// Standard base64 uses '=' padding; RawURLEncoding does not.
	padded := strings.Repeat("a", csrfTokenExpectedLength-1) + "="
	if validateCSRFTokenFormat(padded) {
		t.Fatal("expected padded base64 to fail (not valid RawURL format)")
	}
}

// ── validateProofURL ──────────────────────────────────────────────────────────

func TestValidateProofURLAcceptsHTTPS(t *testing.T) {
	if !validateProofURL("https://storage.example.com/proof.pdf") {
		t.Fatal("expected https URL to be valid")
	}
}

func TestValidateProofURLAcceptsHTTP(t *testing.T) {
	if !validateProofURL("http://localhost/uploads/proof.pdf") {
		t.Fatal("expected http URL to be valid")
	}
}

func TestValidateProofURLRejectsJavaScript(t *testing.T) {
	if validateProofURL("javascript:alert(document.cookie)") {
		t.Fatal("expected javascript: URL to be rejected")
	}
}

func TestValidateProofURLRejectsDataURI(t *testing.T) {
	if validateProofURL("data:text/html,<script>alert(1)</script>") {
		t.Fatal("expected data: URI to be rejected")
	}
}

func TestValidateProofURLRejectsEmpty(t *testing.T) {
	if validateProofURL("") {
		t.Fatal("expected empty URL to be rejected")
	}
}

func TestValidateProofURLRejectsRelativePath(t *testing.T) {
	if validateProofURL("/uploads/proof.pdf") {
		t.Fatal("expected relative path (no scheme) to be rejected")
	}
}

// ── applyAdminSecurityHeaders ─────────────────────────────────────────────────

func TestApplyAdminSecurityHeadersAllPresent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest("GET", "/goadmin/payment-panel/status", nil)

	applyAdminSecurityHeaders(ctx)

	checks := map[string]string{
		"X-Frame-Options":        "DENY",
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	}
	for header, want := range checks {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("header %s: expected %q, got %q", header, want, got)
		}
	}
}

func TestApplyAdminSecurityHeadersCSPPresent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest("GET", "/goadmin/payment-panel/status", nil)

	applyAdminSecurityHeaders(ctx)

	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("expected frame-ancestors none in CSP, got: %s", csp)
	}
}

// ── logAdminAudit ─────────────────────────────────────────────────────────────

func TestLogAdminAuditContainsRequiredFields(t *testing.T) {
	var buf strings.Builder
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	logAdminAudit("admin-123", "update_payment_status", "pay-456", "success")

	out := buf.String()
	for _, want := range []string{"admin-123", "update_payment_status", "pay-456", "success"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in audit log output: %s", want, out)
		}
	}
}

func TestLogAdminAuditDoesNotPanic(t *testing.T) {
	logAdminAudit("", "", "", "")
}
