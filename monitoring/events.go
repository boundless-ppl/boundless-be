package monitoring

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/newrelic/go-agent/v3/newrelic"
)

const defaultServiceName = "boundless-be"

var (
	mu  sync.RWMutex
	app *newrelic.Application
)

func SetApp(nrApp *newrelic.Application) {
	mu.Lock()
	defer mu.Unlock()
	app = nrApp
}

func TrackLoginAttempt(userID string, success bool, reason string, startedAt time.Time, err error) {
	record("LoginAttempt", map[string]any{
		"userIdHash": hashValue(userID),
		"success":    success,
		"reason":     strings.TrimSpace(reason),
		"errorType":  classifyErr(err),
		"latencyMs":  latencyMillis(startedAt),
	})
}

func TrackPaymentLifecycle(paymentID, subscriptionID, fromStatus, toStatus string, amount int64, initiator string, startedAt time.Time, err error) {
	record("PaymentLifecycle", map[string]any{
		"paymentId":      strings.TrimSpace(paymentID),
		"subscriptionId": strings.TrimSpace(subscriptionID),
		"fromStatus":     strings.TrimSpace(fromStatus),
		"toStatus":       strings.TrimSpace(toStatus),
		"amount":         amount,
		"currency":       "IDR",
		"initiator":      strings.TrimSpace(initiator),
		"success":        err == nil,
		"errorType":      classifyErr(err),
		"latencyMs":      latencyMillis(startedAt),
	})
}

func TrackRecommendationRequest(recommendationType, submissionID, provider string, resultCount int, statusCode int, startedAt time.Time, err error) {
	record("RecommendationRequest", map[string]any{
		"recommendationType": strings.TrimSpace(recommendationType),
		"submissionId":       strings.TrimSpace(submissionID),
		"provider":           strings.TrimSpace(provider),
		"resultCount":        resultCount,
		"httpStatusCode":     statusCode,
		"success":            err == nil,
		"errorType":          classifyErr(err),
		"latencyMs":          latencyMillis(startedAt),
	})
}

func TrackDocumentUpload(documentID, documentType, storageProvider, mimeType string, fileSizeBytes int64, startedAt time.Time, err error) {
	record("DocumentUpload", map[string]any{
		"documentId":      strings.TrimSpace(documentID),
		"documentType":    strings.TrimSpace(documentType),
		"storageProvider": strings.TrimSpace(storageProvider),
		"fileSizeBytes":   fileSizeBytes,
		"mimeType":        strings.TrimSpace(mimeType),
		"success":         err == nil,
		"errorType":       classifyErr(err),
		"latencyMs":       latencyMillis(startedAt),
	})
}

func TrackExternalDependencyCall(dependency, operation, target string, statusCode int, startedAt time.Time, err error) {
	record("ExternalDependencyCall", map[string]any{
		"dependency":     strings.TrimSpace(dependency),
		"operation":      strings.TrimSpace(operation),
		"target":         strings.TrimSpace(target),
		"httpStatusCode": statusCode,
		"success":        err == nil,
		"errorType":      classifyErr(err),
		"latencyMs":      latencyMillis(startedAt),
	})
}

func record(eventType string, attrs map[string]any) {
	nr := getApp()
	if nr == nil {
		return
	}

	attrs["service"] = serviceName()
	attrs["environment"] = environmentName()
	if _, ok := attrs["success"]; !ok {
		attrs["success"] = true
	}

	nr.RecordCustomEvent(eventType, attrs)
}

func getApp() *newrelic.Application {
	mu.RLock()
	defer mu.RUnlock()
	return app
}

func serviceName() string {
	name := strings.TrimSpace(os.Getenv("NEW_RELIC_APP_NAME"))
	if name == "" {
		return defaultServiceName
	}
	return name
}

func environmentName() string {
	candidates := []string{"APP_ENV", "ENVIRONMENT", "GO_ENV"}
	for _, key := range candidates {
		val := strings.TrimSpace(os.Getenv(key))
		if val != "" {
			return val
		}
	}
	return "unknown"
}

func hashValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:8])
}

func classifyErr(err error) string {
	if err == nil {
		return ""
	}
	return "internal_error"
}

func latencyMillis(startedAt time.Time) float64 {
	if startedAt.IsZero() {
		return 0
	}
	return float64(time.Since(startedAt).Microseconds()) / 1000.0
}
