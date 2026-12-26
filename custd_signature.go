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

	defaultSignatureTolerance = 5 * time.Minute
)

var custdSignaturePattern = regexp.MustCompile(`^t=(\d{1,15}),v1=([0-9a-f]{64})$`)

// SignatureInput is one signed call from Custd.
type SignatureInput struct {
	// Secret is the webhook's signing secret, or the environment's job signing secret.
	Secret string
	// Header is the signature header exactly as received.
	Header string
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
	match := custdSignaturePattern.FindStringSubmatch(input.Header)
	if match == nil || input.Secret == "" {
		return false
	}
	signedAt, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return false
	}
	if input.Tolerance == 0 {
		input.Tolerance = defaultSignatureTolerance
	}
	if input.Now.IsZero() {
		input.Now = time.Now()
	}
	if age := input.Now.Unix() - signedAt; max(age, -age) > int64(input.Tolerance/time.Second) {
		return false
	}
	signature, err := hex.DecodeString(match[2])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(input.Secret))
	mac.Write([]byte(match[1] + "."))
	mac.Write(input.Body)
	return hmac.Equal(mac.Sum(nil), signature)
}
