package httpx

import (
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"github.com/shopclass/commerce/platform/principal"
)

// Development values are published (.env.example, docker-compose fallbacks),
// so a deployment that kept one would hand an attacker that secret: signing
// order links, forging principal tokens, the gateway secret, database and
// Redis passwords. Every service checks its whole environment at startup and
// refuses to run in production with any of them.

// developmentMarker is in every placeholder value of .env.example.
const developmentMarker = "development-only"

// publishedValues are development values that lack the marker.
var publishedValues = map[string]bool{
	"local-metrics-token":          true, // docker-compose METRICS_TOKEN fallback
	principal.DevelopmentSeed:      true,
	principal.DevelopmentVerifyKey: true,
}

// isProduction reports whether the service serves the public site over
// https, the same signal the gateway uses for its signing key.
func isProduction(environ map[string]string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(environ["APP_PUBLIC_URL"])), "https://")
}

// developmentSecrets lists the variables that hold a published development
// value, sorted; empty outside production. It returns names, never values.
func developmentSecrets(environ map[string]string) []string {
	if !isProduction(environ) {
		return nil
	}
	names := []string{}
	for name, value := range environ {
		if strings.Contains(strings.ToLower(value), developmentMarker) || publishedValues[strings.TrimSpace(value)] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// RefuseDevelopmentSecrets stops the service when it runs in production
// (APP_PUBLIC_URL is https) with a published development value in its
// environment. Call it first in main.
func RefuseDevelopmentSecrets() {
	environ := map[string]string{}
	for _, entry := range os.Environ() {
		if name, value, ok := strings.Cut(entry, "="); ok {
			environ[name] = value
		}
	}
	if names := developmentSecrets(environ); len(names) > 0 {
		log.Fatal(fmt.Errorf("refusing to start: %s hold published development values while APP_PUBLIC_URL is https; "+
			"set real secrets (see .env.example)", strings.Join(names, ", ")))
	}
}
