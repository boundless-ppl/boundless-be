package service

import (
	"strings"
	"testing"
	"time"

	"boundless-be/errs"
	"boundless-be/model"
)

// ── parseRequiredStatus ───────────────────────────────────────────────────────

func TestParseRequiredStatusSuccess(t *testing.T) {
	s, err := parseRequiredStatus("success")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if s != model.PaymentStatusSuccess {
		t.Fatalf("expected success, got %s", s)
	}
}

func TestParseRequiredStatusFailed(t *testing.T) {
	s, err := parseRequiredStatus("failed")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if s != model.PaymentStatusFailed {
		t.Fatalf("expected failed, got %s", s)
	}
}

func TestParseRequiredStatusPending(t *testing.T) {
	s, err := parseRequiredStatus("pending")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if s != model.PaymentStatusPending {
		t.Fatalf("expected pending, got %s", s)
	}
}

func TestParseRequiredStatusRejectAlias(t *testing.T) {
	s, err := parseRequiredStatus("reject")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if s != model.PaymentStatusFailed {
		t.Fatalf("expected failed for alias 'reject', got %s", s)
	}
}

func TestParseRequiredStatusRejectedAlias(t *testing.T) {
	s, err := parseRequiredStatus("rejected")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if s != model.PaymentStatusFailed {
		t.Fatalf("expected failed for alias 'rejected', got %s", s)
	}
}

func TestParseRequiredStatusCaseInsensitive(t *testing.T) {
	s, err := parseRequiredStatus("SUCCESS")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if s != model.PaymentStatusSuccess {
		t.Fatalf("expected success, got %s", s)
	}
}

func TestParseRequiredStatusTrimsWhitespace(t *testing.T) {
	s, err := parseRequiredStatus("  failed  ")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if s != model.PaymentStatusFailed {
		t.Fatalf("expected failed, got %s", s)
	}
}

func TestParseRequiredStatusRejectsUnknown(t *testing.T) {
	_, err := parseRequiredStatus("approved")
	if err != errs.ErrInvalidPaymentStatus {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidPaymentStatus, err)
	}
}

func TestParseRequiredStatusRejectsEmpty(t *testing.T) {
	_, err := parseRequiredStatus("")
	if err != errs.ErrInvalidPaymentStatus {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidPaymentStatus, err)
	}
}

// ── parseOptionalStatus ───────────────────────────────────────────────────────

func TestParseOptionalStatusEmpty(t *testing.T) {
	s, err := parseOptionalStatus("")
	if err != nil {
		t.Fatalf("expected nil error for empty string, got %v", err)
	}
	if s != model.PaymentStatus("") {
		t.Fatalf("expected empty status, got %s", s)
	}
}

func TestParseOptionalStatusWhitespaceOnly(t *testing.T) {
	s, err := parseOptionalStatus("   ")
	if err != nil {
		t.Fatalf("expected nil error for whitespace, got %v", err)
	}
	if s != model.PaymentStatus("") {
		t.Fatalf("expected empty status for whitespace, got %s", s)
	}
}

func TestParseOptionalStatusSuccess(t *testing.T) {
	s, err := parseOptionalStatus("success")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if s != model.PaymentStatusSuccess {
		t.Fatalf("expected success, got %s", s)
	}
}

func TestParseOptionalStatusRejectsInvalid(t *testing.T) {
	_, err := parseOptionalStatus("unknown")
	if err != errs.ErrInvalidPaymentStatus {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidPaymentStatus, err)
	}
}

// ── parseStartDate ────────────────────────────────────────────────────────────

func TestParseStartDateNilReturnsNow(t *testing.T) {
	before := time.Now().UTC()
	t1, err := parseStartDate(nil)
	after := time.Now().UTC()
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if t1.Before(before) || t1.After(after) {
		t.Fatalf("expected time near now, got %s", t1)
	}
}

func TestParseStartDateEmptyStringReturnsNow(t *testing.T) {
	empty := "  "
	before := time.Now().UTC()
	t1, err := parseStartDate(&empty)
	after := time.Now().UTC()
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if t1.Before(before) || t1.After(after) {
		t.Fatalf("expected time near now for empty string, got %s", t1)
	}
}

func TestParseStartDateDateFormat(t *testing.T) {
	d := "2026-04-10"
	t1, err := parseStartDate(&d)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if t1.Format("2006-01-02") != "2026-04-10" {
		t.Fatalf("expected 2026-04-10, got %s", t1.Format("2006-01-02"))
	}
}

func TestParseStartDateRFC3339Format(t *testing.T) {
	d := "2026-05-01T08:30:00Z"
	t1, err := parseStartDate(&d)
	if err != nil {
		t.Fatalf("expected nil error for RFC3339, got %v", err)
	}
	if t1.UTC().Format(time.RFC3339) != "2026-05-01T08:30:00Z" {
		t.Fatalf("expected RFC3339 parse, got %s", t1.UTC().Format(time.RFC3339))
	}
}

func TestParseStartDateInvalidFormat(t *testing.T) {
	d := "not-a-date"
	_, err := parseStartDate(&d)
	if err != errs.ErrInvalidInput {
		t.Fatalf("expected %v, got %v", errs.ErrInvalidInput, err)
	}
}

// ── sanitizeQRISURL ───────────────────────────────────────────────────────────

func TestSanitizeQRISURLEmptyReturnsDash(t *testing.T) {
	if got := sanitizeQRISURL(""); got != "-" {
		t.Fatalf("expected '-' for empty URL, got %s", got)
	}
}

func TestSanitizeQRISURLWhitespaceReturnsDash(t *testing.T) {
	if got := sanitizeQRISURL("   "); got != "-" {
		t.Fatalf("expected '-' for whitespace URL, got %s", got)
	}
}

func TestSanitizeQRISURLHTTPSPreserved(t *testing.T) {
	url := "https://cdn.example.com/qris.png"
	if got := sanitizeQRISURL(url); got != url {
		t.Fatalf("expected %s, got %s", url, got)
	}
}

func TestSanitizeQRISURLHTTPPreserved(t *testing.T) {
	url := "http://localhost/qris.png"
	if got := sanitizeQRISURL(url); got != url {
		t.Fatalf("expected %s, got %s", url, got)
	}
}

func TestSanitizeQRISURLJavaScriptReturnsDash(t *testing.T) {
	if got := sanitizeQRISURL("javascript:alert(1)"); got != "-" {
		t.Fatalf("expected '-' for javascript: URL, got %s", got)
	}
}

func TestSanitizeQRISURLDataURIReturnsDash(t *testing.T) {
	if got := sanitizeQRISURL("data:text/html,<script>alert(1)</script>"); got != "-" {
		t.Fatalf("expected '-' for data: URI, got %s", got)
	}
}

// ── generateTransactionID ─────────────────────────────────────────────────────

func TestGenerateTransactionIDPrefix(t *testing.T) {
	id := generateTransactionID(time.Now())
	if !strings.HasPrefix(id, "PAY-") {
		t.Fatalf("expected PAY- prefix, got %s", id)
	}
}

func TestGenerateTransactionIDContainsDate(t *testing.T) {
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	id := generateTransactionID(now)
	if !strings.Contains(id, "20260510") {
		t.Fatalf("expected date 20260510 in transaction ID, got %s", id)
	}
}

func TestGenerateTransactionIDUnique(t *testing.T) {
	now := time.Now()
	id1 := generateTransactionID(now)
	id2 := generateTransactionID(now)
	if id1 == id2 {
		t.Fatalf("expected unique transaction IDs, got identical: %s", id1)
	}
}

// ── trimPtr ───────────────────────────────────────────────────────────────────

func TestTrimPtrNilReturnsNil(t *testing.T) {
	if got := trimPtr(nil); got != nil {
		t.Fatalf("expected nil for nil input, got %v", got)
	}
}

func TestTrimPtrEmptyStringReturnsNil(t *testing.T) {
	s := "   "
	if got := trimPtr(&s); got != nil {
		t.Fatalf("expected nil for whitespace-only string, got %v", got)
	}
}

func TestTrimPtrTrimsValue(t *testing.T) {
	s := "  hello  "
	got := trimPtr(&s)
	if got == nil || *got != "hello" {
		t.Fatalf("expected 'hello', got %v", got)
	}
}

func TestTrimPtrPreservesNonWhitespace(t *testing.T) {
	s := "no-trim"
	got := trimPtr(&s)
	if got == nil || *got != "no-trim" {
		t.Fatalf("expected 'no-trim', got %v", got)
	}
}

// ── cloneBenefits ─────────────────────────────────────────────────────────────

func TestCloneBenefitsReturnsIndependentSlice(t *testing.T) {
	original := []string{"A", "B", "C"}
	clone := cloneBenefits(original)

	clone[0] = "X"
	if original[0] != "A" {
		t.Fatal("expected clone to be independent from original")
	}
}

func TestCloneBenefitsMatchesLength(t *testing.T) {
	original := []string{"Scholar", "Premium", "All"}
	clone := cloneBenefits(original)
	if len(clone) != len(original) {
		t.Fatalf("expected same length %d, got %d", len(original), len(clone))
	}
}

func TestCloneBenefitsEmptySlice(t *testing.T) {
	clone := cloneBenefits([]string{})
	if len(clone) != 0 {
		t.Fatalf("expected empty clone, got %d items", len(clone))
	}
}

// ── statusAliases map (OCP demonstration) ────────────────────────────────────

func TestStatusAliasesMapIsDrivenByData(t *testing.T) {
	// OCP: verify the alias map drives parseRequiredStatus without modifying
	// the function itself. Adding a new entry to statusAliases is enough.
	const sentinel = "_test_alias_"
	statusAliases[sentinel] = model.PaymentStatusFailed
	defer delete(statusAliases, sentinel)

	s, err := parseRequiredStatus(sentinel)
	if err != nil {
		t.Fatalf("expected newly added alias to be accepted, got %v", err)
	}
	if s != model.PaymentStatusFailed {
		t.Fatalf("expected failed for sentinel alias, got %s", s)
	}
}

// ── validPaymentStatuses map (OCP demonstration) ─────────────────────────────

func TestValidPaymentStatusesMapIsDrivenByData(t *testing.T) {
	// OCP: verify the valid-status set drives parseRequiredStatus without
	// modifying the function itself. Adding an entry to the map is enough.
	const sentinel = model.PaymentStatus("_test_status_")
	validPaymentStatuses[sentinel] = struct{}{}
	defer delete(validPaymentStatuses, sentinel)

	s, err := parseRequiredStatus(string(sentinel))
	if err != nil {
		t.Fatalf("expected newly added status to be accepted, got %v", err)
	}
	if s != sentinel {
		t.Fatalf("expected sentinel status, got %s", s)
	}
}

// ── BuildPaymentInstruction ───────────────────────────────────────────────────

func TestBuildPaymentInstructionContainsAllFields(t *testing.T) {
	instruction := BuildPaymentInstruction("TX-999", 150000, "IDR", "+6281234567890")
	for _, want := range []string{"TX-999", "150000", "IDR", "+6281234567890"} {
		if !strings.Contains(instruction, want) {
			t.Errorf("expected %q in instruction: %s", want, instruction)
		}
	}
}
