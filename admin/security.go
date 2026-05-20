package admin

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// DIP: injectable reader allows tests to simulate crypto/rand failures.
var randReader io.Reader = rand.Reader

const (
	adminCSRFCookieName = "goadmin_csrf"
	maxAdminNoteLength  = 1000

	// csrfTokenExpectedLength is the character count of a base64url-encoded
	// 32-byte token without padding (ceil(32*4/3) = 43).
	csrfTokenExpectedLength = 43

	maxAdminEmailLength    = 254
	maxAdminPasswordLength = 128
)

func applyAdminSecurityHeaders(ctx *gin.Context) {
	ctx.Header("X-Frame-Options", "DENY")
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.Header("Referrer-Policy", "no-referrer")
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Content-Security-Policy", "default-src 'self' 'unsafe-inline' data: blob:; frame-ancestors 'none'")
}

func generateCSRFToken() (string, error) {
	b := make([]byte, 32)
	if _, err := io.ReadFull(randReader, b); err != nil {
		return "", fmt.Errorf("generate csrf token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}

func setAdminCSRFCookie(ctx *gin.Context, token string) {
	secure := ctx.Request.TLS != nil || strings.EqualFold(strings.TrimSpace(ctx.GetHeader("X-Forwarded-Proto")), "https")
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     adminCSRFCookieName,
		Value:    token,
		Path:     "/" + urlPrefix,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   15 * 60,
	})
}

func validateCSRFTokenFormat(token string) bool {
	if len(token) != csrfTokenExpectedLength {
		return false
	}
	for _, c := range token {
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func validateAdminCSRF(ctx *gin.Context) bool {
	cookie, err := ctx.Request.Cookie(adminCSRFCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return false
	}

	formToken := strings.TrimSpace(ctx.PostForm("csrf_token"))
	if formToken == "" {
		return false
	}

	if !validateCSRFTokenFormat(cookie.Value) || !validateCSRFTokenFormat(formToken) {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(formToken)) == 1
}

func validatePaymentStatusUpdateInput(paymentID, status, adminNote string) (string, string, *string, error) {
	paymentID = strings.TrimSpace(paymentID)
	if _, err := uuid.Parse(paymentID); err != nil {
		return "", "", nil, fmt.Errorf("invalid payment id")
	}

	status = strings.ToLower(strings.TrimSpace(status))
	if status != "success" && status != "failed" {
		return "", "", nil, fmt.Errorf("invalid payment status")
	}

	adminNote = strings.TrimSpace(adminNote)
	if adminNote == "" {
		return paymentID, status, nil, nil
	}

	if !utf8.ValidString(adminNote) {
		return "", "", nil, fmt.Errorf("invalid admin note encoding")
	}
	if utf8.RuneCountInString(adminNote) > maxAdminNoteLength {
		return "", "", nil, fmt.Errorf("admin note too long")
	}

	return paymentID, status, &adminNote, nil
}

func validateProofURL(rawURL string) bool {
	if rawURL == "" {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	return scheme == "http" || scheme == "https"
}

func logAdminAudit(adminUserID, action, resourceID, detail string) {
	log.Printf("AUDIT adminUserID=%s action=%s resourceID=%s detail=%s timestamp=%s",
		adminUserID, action, resourceID, detail,
		time.Now().UTC().Format(time.RFC3339))
}
