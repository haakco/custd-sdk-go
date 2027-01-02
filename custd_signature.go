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
	// WorkflowSignatureHeader carries the signature on a workflow call to your app.
	WorkflowSignatureHeader = "X-Custd-Workflow-Signature"
	// WorkflowSignaturePreviousHeader carries the signature signed with the previous workflow secret for 24 hours after a rotation.
	WorkflowSignaturePreviousHeader = "X-Custd-Workflow-Signature-Previous"
	// NotificationSignatureHeader carries the signature on an alert or app notification webhook.
	NotificationSignatureHeader = "X-Custd-Signature"
	// NotificationTimestampHeader carries the Unix time that NotificationSignatureHeader signs.
	NotificationTimestampHeader = "X-Custd-Timestamp"

	defaultSignatureTolerance = 5 * time.Minute
)

var (
	custdSignaturePattern        = regexp.MustCompile(`^t=(\d{1,15}),v1=([0-9a-f]{64})$`)
	notificationSignaturePattern = regexp.MustCompile(`^v1=([0-9a-f]{64})$`)
	notificationTimestampPattern = regexp.MustCompile(`^\d{1,15}$`)
)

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

// NotificationSignatureInput is one alert or app notification webhook call from Custd.
type NotificationSignatureInput struct {
	// Secret is the webhook's signing secret.
	Secret string
	// Header is the X-Custd-Signature header exactly as received.
	Header string
	// Timestamp is the X-Custd-Timestamp header exactly as received.
	Timestamp string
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
	check := signatureCheck{
		secrets: []string{input.Secret, input.PreviousSecret}, body: input.Body, tolerance: input.Tolerance, now: input.Now,
	}
	for _, header := range []string{input.Header, input.PreviousHeader} {
		match := custdSignaturePattern.FindStringSubmatch(header)
		if match != nil && check.accepts(match[1], match[2]) {
			return true
		}
	}
	return false
}

// VerifyNotificationSignature reports whether Custd signed this alert or app notification
// webhook recently. It is false for anything malformed.
func VerifyNotificationSignature(input NotificationSignatureInput) bool {
	match := notificationSignaturePattern.FindStringSubmatch(input.Header)
	if match == nil || !notificationTimestampPattern.MatchString(input.Timestamp) {
		return false
	}
	check := signatureCheck{
		secrets: []string{input.Secret}, body: input.Body, tolerance: input.Tolerance, now: input.Now,
	}
	return check.accepts(input.Timestamp, match[1])
}

// signatureCheck is what every Custd signature is checked against, whichever headers carry it.
type signatureCheck struct {
	secrets   []string
	body      []byte
	tolerance time.Duration
	now       time.Time
}

func (c signatureCheck) accepts(timestamp, hexSignature string) bool {
	if !c.isRecentText(timestamp) {
		return false
	}
	signature, err := hex.DecodeString(hexSignature)
	if err != nil {
		return false
	}
	for _, secret := range c.secrets {
		if secret == "" {
			continue
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(timestamp + "."))
		mac.Write(c.body)
		if hmac.Equal(mac.Sum(nil), signature) {
			return true
		}
	}
	return false
}

func (c signatureCheck) isRecentText(timestamp string) bool {
	signedAt, err := strconv.ParseInt(timestamp, 10, 64)
	return err == nil && c.isRecent(signedAt)
}

func (c signatureCheck) isRecent(signedAt int64) bool {
	tolerance := c.tolerance
	if tolerance == 0 {
		tolerance = defaultSignatureTolerance
	}
	now := c.now
	if now.IsZero() {
		now = time.Now()
	}
	age := now.Unix() - signedAt
	return tolerance > 0 && max(age, -age) <= int64(tolerance/time.Second)
}
