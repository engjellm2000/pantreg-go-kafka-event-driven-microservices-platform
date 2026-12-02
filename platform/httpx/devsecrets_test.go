package httpx

import (
	"bufio"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/principal"
)

func TestDevelopmentSecrets(t *testing.T) {
	environ := map[string]string{
		"APP_PUBLIC_URL":          "https://shop.example",
		"AUTH_GATEWAY_SECRET":     "development-only-replace-with-a-secret-manager-value",
		"DATABASE_URL":            "postgres://orders:Development-Only-change-me@orders-db:5432/orders",
		"METRICS_TOKEN":           "local-metrics-token",
		"PRINCIPAL_VERIFY_KEY":    principal.DevelopmentVerifyKey,
		"PRINCIPAL_SIGNING_KEY":   principal.DevelopmentSeed,
		"ORDER_TRACKING_SECRET":   "a-real-randomly-generated-secret-value-0123456789",
		"KAFKA_BOOTSTRAP_SERVERS": "kafka:9092",
	}
	want := []string{"AUTH_GATEWAY_SECRET", "DATABASE_URL", "METRICS_TOKEN", "PRINCIPAL_SIGNING_KEY", "PRINCIPAL_VERIFY_KEY"}
	if got := developmentSecrets(environ); !reflect.DeepEqual(got, want) {
		t.Fatalf("production = %v, want %v", got, want)
	}

	// Local development (http) may use them.
	for _, url := range []string{"http://localhost:3000", "", "  "} {
		environ["APP_PUBLIC_URL"] = url
		if got := developmentSecrets(environ); len(got) != 0 {
			t.Fatalf("APP_PUBLIC_URL=%q flagged %v", url, got)
		}
	}
	environ["APP_PUBLIC_URL"] = " HTTPS://shop.example "
	if got := developmentSecrets(environ); len(got) != len(want) {
		t.Fatalf("uppercase https not treated as production: %v", got)
	}

	clean := map[string]string{"APP_PUBLIC_URL": "https://shop.example", "METRICS_TOKEN": "4f9c0e7d1a2b"}
	if got := developmentSecrets(clean); len(got) != 0 {
		t.Fatalf("real values flagged: %v", got)
	}
}

// Every secret placeholder in .env.example must be one the guard recognises,
// so a deployment that copies the file cannot start on https.
func TestEnvExamplePlaceholdersAreRecognised(t *testing.T) {
	file, err := os.Open("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	environ := map[string]string{}
	secretish := []string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") || value == "" {
			continue
		}
		environ[name] = value
		upper := strings.ToUpper(name)
		for _, marker := range []string{"SECRET", "PASSWORD", "PEPPER", "TOKEN", "_KEY", "DATABASE_URL", "REDIS_URL"} {
			if strings.Contains(upper, marker) && !strings.HasSuffix(upper, "_EXPOSE_TOKENS") {
				secretish = append(secretish, name)
				break
			}
		}
	}
	if len(secretish) == 0 {
		t.Fatal("no secrets found in .env.example")
	}
	// The file's own APP_PUBLIC_URL is the local http one; deploy it on https.
	environ["APP_PUBLIC_URL"] = "https://shop.example"
	flagged := map[string]bool{}
	for _, name := range developmentSecrets(environ) {
		flagged[name] = true
	}
	for _, name := range secretish {
		if !flagged[name] {
			t.Errorf(".env.example %s has a value the guard does not recognise as a placeholder", name)
		}
	}
}
