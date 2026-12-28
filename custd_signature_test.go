package custd_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
)

func signTestBody(secret string, signedAt int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%d.", signedAt)
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", signedAt, hex.EncodeToString(mac.Sum(nil)))
}

func TestVerifySignatureDualKeyRotationAndGuards(t *testing.T) {
	const (
		oldSecret = "jobsec_old_secret"
		newSecret = "jobsec_new_secret"
		nowUnix   = int64(1797600000)
	)
	body := []byte(`{"jobId":"job-1"}`)
	now := time.Unix(nowUnix, 0)
	newHeader := signTestBody(newSecret, nowUnix, body)
	oldHeader := signTestBody(oldSecret, nowUnix, body)
	expiredOldHeader := signTestBody(oldSecret, nowUnix-301, body)

	if custd.JobSignaturePreviousHeader != "X-Custd-Job-Signature-Previous" {
		t.Fatalf("JobSignaturePreviousHeader = %q, want X-Custd-Job-Signature-Previous", custd.JobSignaturePreviousHeader)
	}

	t.Run("accepts previous header with single old secret during rotation", func(t *testing.T) {
		ok := custd.VerifySignature(custd.SignatureInput{
			Secret:         oldSecret,
			Header:         newHeader,
			PreviousHeader: oldHeader,
			Body:           body,
			Now:            now,
		})
		if !ok {
			t.Fatal("expected previous header signed with old secret to verify")
		}
	})

	t.Run("accepts primary header with previous secret during rotation", func(t *testing.T) {
		ok := custd.VerifySignature(custd.SignatureInput{
			Secret:         newSecret,
			PreviousSecret: oldSecret,
			Header:         oldHeader,
			Body:           body,
			Now:            now,
		})
		if !ok {
			t.Fatal("expected primary header signed with previous secret to verify")
		}
	})

	t.Run("accepts previous header with previous secret", func(t *testing.T) {
		ok := custd.VerifySignature(custd.SignatureInput{
			Secret:         "jobsec_unrelated",
			PreviousSecret: oldSecret,
			Header:         newHeader,
			PreviousHeader: oldHeader,
			Body:           body,
			Now:            now,
		})
		if !ok {
			t.Fatal("expected previous header signed with previous secret to verify")
		}
	})

	t.Run("rejects expired previous header", func(t *testing.T) {
		ok := custd.VerifySignature(custd.SignatureInput{
			Secret:         oldSecret,
			Header:         newHeader,
			PreviousHeader: expiredOldHeader,
			Body:           body,
			Now:            now,
		})
		if ok {
			t.Fatal("expected expired previous header to be rejected")
		}
	})

	t.Run("rejects tampered body for previous header", func(t *testing.T) {
		ok := custd.VerifySignature(custd.SignatureInput{
			Secret:         oldSecret,
			Header:         newHeader,
			PreviousHeader: oldHeader,
			Body:           []byte(`{"jobId":"job-2"}`),
			Now:            now,
		})
		if ok {
			t.Fatal("expected tampered body to be rejected")
		}
	})

	t.Run("rejects negative tolerance including sub-second negative durations", func(t *testing.T) {
		for _, tol := range []time.Duration{-10 * time.Second, -500 * time.Millisecond, -1} {
			ok := custd.VerifySignature(custd.SignatureInput{
				Secret:    newSecret,
				Header:    newHeader,
				Body:      body,
				Now:       now,
				Tolerance: tol,
			})
			if ok {
				t.Fatalf("expected negative tolerance %v to be rejected", tol)
			}
		}
	})
}

func TestSigningSecretResponseDualKeyJSONAndRedaction(t *testing.T) {
	const (
		primary  = "jobsec_primary_super_secret"
		previous = "jobsec_previous_super_secret"
	)
	expires := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	raw := fmt.Sprintf(
		`{"signingSecret":%q,"previousSigningSecret":%q,"previousSigningSecretExpiresAt":%q}`,
		primary,
		previous,
		expires.Format(time.RFC3339),
	)

	var decoded custd.SigningSecretResponse
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("unmarshal SigningSecretResponse: %v", err)
	}
	if decoded.SigningSecret != primary {
		t.Fatalf("SigningSecret = %q, want %q", decoded.SigningSecret, primary)
	}
	if decoded.PreviousSigningSecret != previous {
		t.Fatalf("PreviousSigningSecret = %q, want %q", decoded.PreviousSigningSecret, previous)
	}
	if decoded.PreviousSigningSecretExpiresAt == nil || !decoded.PreviousSigningSecretExpiresAt.Equal(expires) {
		t.Fatalf("PreviousSigningSecretExpiresAt = %v, want %v", decoded.PreviousSigningSecretExpiresAt, expires)
	}

	for _, rendered := range []string{
		fmt.Sprint(decoded),
		fmt.Sprintf("%#v", decoded),
		decoded.LogValue().String(),
	} {
		if strings.Contains(rendered, primary) {
			t.Fatalf("rendered output leaked primary secret: %q", rendered)
		}
		if strings.Contains(rendered, previous) {
			t.Fatalf("rendered output leaked previous secret: %q", rendered)
		}
		if !strings.Contains(rendered, "[REDACTED]") {
			t.Fatalf("rendered output missing [REDACTED]: %q", rendered)
		}
	}
}
