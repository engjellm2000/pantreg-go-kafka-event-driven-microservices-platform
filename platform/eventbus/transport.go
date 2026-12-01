package eventbus

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl"
	"github.com/segmentio/kafka-go/sasl/plain"
	"github.com/segmentio/kafka-go/sasl/scram"
)

// Kafka connection security is configured from the environment so the same
// image runs against the local PLAINTEXT broker and a managed TLS+SASL cluster:
//
//	KAFKA_TLS=true                   enable TLS (system roots)
//	KAFKA_TLS_CA_FILE=/path/ca.pem   optional private CA bundle
//	KAFKA_SASL_MECHANISM=SCRAM-SHA-512 | SCRAM-SHA-256 | PLAIN
//	KAFKA_SASL_USERNAME / KAFKA_SASL_PASSWORD
type security struct {
	tls  *tls.Config
	sasl sasl.Mechanism
}

func loadSecurity() (security, error) {
	var sec security
	if strings.EqualFold(os.Getenv("KAFKA_TLS"), "true") {
		config := &tls.Config{MinVersion: tls.VersionTLS12}
		if caFile := os.Getenv("KAFKA_TLS_CA_FILE"); caFile != "" {
			pem, err := os.ReadFile(caFile)
			if err != nil {
				return sec, fmt.Errorf("read KAFKA_TLS_CA_FILE: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return sec, errors.New("KAFKA_TLS_CA_FILE contains no certificates")
			}
			config.RootCAs = pool
		}
		sec.tls = config
	}
	mechanism := strings.ToUpper(strings.TrimSpace(os.Getenv("KAFKA_SASL_MECHANISM")))
	if mechanism == "" {
		return sec, nil
	}
	user, password := os.Getenv("KAFKA_SASL_USERNAME"), os.Getenv("KAFKA_SASL_PASSWORD")
	if user == "" || password == "" {
		return sec, errors.New("KAFKA_SASL_USERNAME and KAFKA_SASL_PASSWORD are required with KAFKA_SASL_MECHANISM")
	}
	if sec.tls == nil {
		return sec, errors.New("KAFKA_SASL_MECHANISM requires KAFKA_TLS=true so credentials are never sent in clear text")
	}
	switch mechanism {
	case "PLAIN":
		sec.sasl = plain.Mechanism{Username: user, Password: password}
	case "SCRAM-SHA-256", "SCRAM-SHA-512":
		algorithm := scram.SHA256
		if mechanism == "SCRAM-SHA-512" {
			algorithm = scram.SHA512
		}
		m, err := scram.Mechanism(algorithm, user, password)
		if err != nil {
			return sec, err
		}
		sec.sasl = m
	default:
		return sec, fmt.Errorf("unsupported KAFKA_SASL_MECHANISM %q", mechanism)
	}
	return sec, nil
}

var (
	defaultSecurity    security
	defaultSecurityErr error
)

func init() {
	defaultSecurity, defaultSecurityErr = loadSecurity()
}

func mustSecurity() security {
	if defaultSecurityErr != nil {
		panic("invalid Kafka security configuration: " + defaultSecurityErr.Error())
	}
	return defaultSecurity
}

// CheckSecurity reports a misconfigured Kafka TLS/SASL environment at start-up.
func CheckSecurity() error { return defaultSecurityErr }

func newDialer() *kafka.Dialer {
	sec := mustSecurity()
	return &kafka.Dialer{Timeout: 10 * time.Second, DualStack: true, TLS: sec.tls, SASLMechanism: sec.sasl}
}

func newTransport() *kafka.Transport {
	sec := mustSecurity()
	return &kafka.Transport{TLS: sec.tls, SASL: sec.sasl, DialTimeout: 10 * time.Second}
}

func newWriter(brokers []string, topic string) *kafka.Writer {
	return &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
		Transport:    newTransport(),
	}
}
