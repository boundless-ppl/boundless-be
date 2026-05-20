package admin

import (
	"testing"
)

func TestLoadSuperuserCredentialsSuccess(t *testing.T) {
	env := func(key string) string {
		switch key {
		case "SUPERUSER_EMAIL":
			return "  Admin@Example.com  "
		case "SUPERUSER_PASSWORD":
			return "StrongPass123!"
		default:
			return ""
		}
	}

	email, password, err := loadSuperuserCredentials(env)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if email != "admin@example.com" {
		t.Fatalf("expected normalized email admin@example.com, got %s", email)
	}
	if password != "StrongPass123!" {
		t.Fatalf("expected unchanged password, got %s", password)
	}
}

func TestLoadSuperuserCredentialsMissingBothEnvVars(t *testing.T) {
	_, _, err := loadSuperuserCredentials(func(string) string { return "" })
	if err == nil {
		t.Fatal("expected error when both env vars are missing")
	}
}

func TestLoadSuperuserCredentialsMissingPassword(t *testing.T) {
	env := func(key string) string {
		if key == "SUPERUSER_EMAIL" {
			return "admin@example.com"
		}
		return ""
	}
	_, _, err := loadSuperuserCredentials(env)
	if err == nil {
		t.Fatal("expected error when SUPERUSER_PASSWORD is missing")
	}
}

func TestLoadSuperuserCredentialsMissingEmail(t *testing.T) {
	env := func(key string) string {
		if key == "SUPERUSER_PASSWORD" {
			return "StrongPass123!"
		}
		return ""
	}
	_, _, err := loadSuperuserCredentials(env)
	if err == nil {
		t.Fatal("expected error when SUPERUSER_EMAIL is missing")
	}
}

func TestLoadSuperuserCredentialsRejectsAdminAdmin(t *testing.T) {
	env := func(key string) string {
		switch key {
		case "SUPERUSER_EMAIL":
			return "admin"
		case "SUPERUSER_PASSWORD":
			return "admin"
		default:
			return ""
		}
	}

	_, _, err := loadSuperuserCredentials(env)
	if err == nil {
		t.Fatal("expected error for insecure admin/admin credentials")
	}
}

func TestLoadSuperuserCredentialsRejectsInvalidEmail(t *testing.T) {
	env := func(key string) string {
		switch key {
		case "SUPERUSER_EMAIL":
			return "not-an-email"
		case "SUPERUSER_PASSWORD":
			return "StrongPass123!"
		default:
			return ""
		}
	}

	_, _, err := loadSuperuserCredentials(env)
	if err == nil {
		t.Fatal("expected error for invalid superuser email")
	}
}

func TestLoadSuperuserCredentialsRejectsWeakPassword(t *testing.T) {
	env := func(key string) string {
		switch key {
		case "SUPERUSER_EMAIL":
			return "admin@example.com"
		case "SUPERUSER_PASSWORD":
			return "weakpass"
		default:
			return ""
		}
	}

	_, _, err := loadSuperuserCredentials(env)
	if err == nil {
		t.Fatal("expected error for weak superuser password")
	}
}

func TestLoadSuperuserCredentialsRejectsPasswordJustBelowMinLength(t *testing.T) {
	env := func(key string) string {
		switch key {
		case "SUPERUSER_EMAIL":
			return "admin@example.com"
		case "SUPERUSER_PASSWORD":
			return "ShortPass1!"
		default:
			return ""
		}
	}

	_, _, err := loadSuperuserCredentials(env)
	if err == nil {
		t.Fatal("expected error for password with length 11 (below minimum 12)")
	}
}

func TestLoadSuperuserCredentialsNormalizesEmailCase(t *testing.T) {
	env := func(key string) string {
		switch key {
		case "SUPERUSER_EMAIL":
			return "  ADMIN@EXAMPLE.COM  "
		case "SUPERUSER_PASSWORD":
			return "StrongPass123!"
		default:
			return ""
		}
	}

	email, _, err := loadSuperuserCredentials(env)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if email != "admin@example.com" {
		t.Fatalf("expected lowercased, trimmed email, got %s", email)
	}
}

func TestLoadSuperuserCredentialsTrimsPasswordWhitespace(t *testing.T) {
	env := func(key string) string {
		switch key {
		case "SUPERUSER_EMAIL":
			return "admin@example.com"
		case "SUPERUSER_PASSWORD":
			return "  StrongPass123!  "
		default:
			return ""
		}
	}

	_, password, err := loadSuperuserCredentials(env)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if password != "StrongPass123!" {
		t.Fatalf("expected trimmed password, got %q", password)
	}
}

func TestIsPaymentPanelTableSubscriptions(t *testing.T) {
	if !isPaymentPanelTable("subscriptions") {
		t.Fatal("expected subscriptions to be a payment panel table")
	}
}

func TestIsPaymentPanelTablePayments(t *testing.T) {
	if !isPaymentPanelTable("payments") {
		t.Fatal("expected payments to be a payment panel table")
	}
}

func TestIsPaymentPanelTableSubscribersView(t *testing.T) {
	if !isPaymentPanelTable("admin_payment_subscribers_v") {
		t.Fatal("expected admin_payment_subscribers_v to be a payment panel table")
	}
}

func TestIsPaymentPanelTableRequestsView(t *testing.T) {
	if !isPaymentPanelTable("admin_payment_requests_v") {
		t.Fatal("expected admin_payment_requests_v to be a payment panel table")
	}
}

func TestIsPaymentPanelTableRejectsUnrelatedTables(t *testing.T) {
	unrelated := []string{"users", "universities", "dream_tracker", "recommendation_results", "funding_options"}
	for _, name := range unrelated {
		if isPaymentPanelTable(name) {
			t.Errorf("expected %s to NOT be a payment panel table", name)
		}
	}
}

// TestTableCustomizersCoversExpectedTables verifies that every table requiring
// special UI treatment has an entry in tableCustomizers.
func TestTableCustomizersCoversExpectedTables(t *testing.T) {
	specialTables := []string{
		"admin_payment_subscribers_v",
		"admin_payment_requests_v",
		"subscriptions",
	}
	for _, name := range specialTables {
		if _, ok := tableCustomizers[name]; !ok {
			t.Errorf("tableCustomizers missing entry for %q", name)
		}
	}
}
