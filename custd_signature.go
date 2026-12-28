package custd

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"time"
)

const (
	// WebhookSignatureHeader carries the signature on a customer webhook delivery.
	WebhookSignatureHeader = "X-Custd-Webhook-Signature"
	// JobSignatureHeader carries the signature on a durable job call to your app.
	JobSignatureHeader = "X-Custd-Job-Signature"
	// JobSignaturePreviousHeader carries the signature signed with the previous job secret during a rotation grace window.
	JobSignaturePreviousHeader = "X-Custd-Job-Signature-Previous"

	defaultSignatureTolerance = 5 * time.Minute
)

var custdSignaturePattern = regexp.MustCompile(`^t=(\d{1,15}),v1=([0-9a-f]{64})$`)

// SignatureInput is one signed call from Custd.
type SignatureInput struct {
	// Secret is the webhook's signing secret, or the environment's job signing secret.
	Secret string
	// PreviousSecret is an optional previous signing secret accepted during a rotation grace window.
	PreviousSecret string
	// Header is the signature header exactly as received.
	Header string
	// PreviousHeader is the optional previous signature header (X-Custd-Job-Signature-Previous)
	// sent during a durable job signing secret rotation grace window.
	PreviousHeader string
	// Body is the raw request body, before any JSON parsing.
	Body []byte
	// Tolerance is how far the signed time may be from now, either way. Default 5 minutes.
	Tolerance time.Duration
	// Now is the current time. Default time.Now(). For tests.
	Now time.Time
}

// VerifySignature reports whether Custd signed this body recently. It is false
// for anything malformed.
func VerifySignature(input SignatureInput) bool {
	if input.Tolerance < 0 {
		return false
	}
	tolerance := input.Tolerance
	if tolerance == 0 {
		tolerance = defaultSignatureTolerance
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	secrets := make([]string, 0, 2)
	if input.Secret != "" {
		secrets = append(secrets, input.Secret)
	}
	if input.PreviousSecret != "" {
		secrets = append(secrets, input.PreviousSecret)
	}
	if len(secrets) == 0 {
		return false
	}
	if verifySingleSignatureHeader(input.Header, secrets, input.Body, now, tolerance) {
		return true
	}
	return verifySingleSignatureHeader(input.PreviousHeader, secrets, input.Body, now, tolerance)
}

func verifySingleSignatureHeader(header string, secrets []string, body []byte, now time.Time, tolerance time.Duration) bool {
	match := custdSignaturePattern.FindStringSubmatch(header)
	if match == nil {
		return false
	}
	signedAt, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return false
	}
	if age := now.Unix() - signedAt; max(age, -age) > int64(tolerance/time.Second) {
		return false
	}
	signature, err := hex.DecodeString(match[2])
	if err != nil {
		return false
	}
	prefix := []byte(match[1] + ".")
	for _, secret := range secrets {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(prefix)
		mac.Write(body)
		if hmac.Equal(mac.Sum(nil), signature) {
			return true
		}
	}
	return false
}
