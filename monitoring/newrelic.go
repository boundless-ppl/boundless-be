package monitoring

import (
	"os"
	"strings"

	"github.com/newrelic/go-agent/v3/newrelic"
)

const defaultAppName = "boundless-be"

func InitNewRelicApp() (*newrelic.Application, error) {
	licenseKey := strings.TrimSpace(os.Getenv("NEW_RELIC_LICENSE_KEY"))
	if licenseKey == "" {
		return nil, nil
	}

	appName := strings.TrimSpace(os.Getenv("NEW_RELIC_APP_NAME"))
	if appName == "" {
		appName = defaultAppName
	}

	return newrelic.NewApplication(
		newrelic.ConfigAppName(appName),
		newrelic.ConfigLicense(licenseKey),
		newrelic.ConfigAppLogForwardingEnabled(true),
		newrelic.ConfigDistributedTracerEnabled(true),
	)
}
