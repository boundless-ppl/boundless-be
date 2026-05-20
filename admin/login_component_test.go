package admin

import (
	"strings"
	"testing"
)

func TestNewEmailLoginComponentReturnsNonNil(t *testing.T) {
	c := newEmailLoginComponent()
	if c == nil {
		t.Fatal("expected non-nil email login component")
	}
	if c.Login == nil {
		t.Fatal("expected embedded Login to be non-nil")
	}
}

func TestEmailLoginComponentGetTemplateReturnsValidTemplate(t *testing.T) {
	c := newEmailLoginComponent()
	tmpl, name := c.GetTemplate()
	if tmpl == nil {
		t.Fatal("expected non-nil template")
	}
	if name != "login_theme1" {
		t.Fatalf("expected template name 'login_theme1', got %q", name)
	}
}

func TestEmailLoginComponentTemplateDefinesLoginTheme(t *testing.T) {
	c := newEmailLoginComponent()
	tmpl, _ := c.GetTemplate()
	if tmpl.Lookup("login_theme1") == nil {
		t.Fatal("expected 'login_theme1' to be defined in template")
	}
}

func TestEmailLoginComponentTemplateContainsPasswordField(t *testing.T) {
	if !strings.Contains(emailLoginTmpl, "password") {
		t.Fatal("expected password field reference in login template")
	}
}

func TestEmailLoginComponentTemplateContainsSigninURL(t *testing.T) {
	if !strings.Contains(emailLoginTmpl, "signin") {
		t.Fatal("expected signin URL reference in login template")
	}
}
