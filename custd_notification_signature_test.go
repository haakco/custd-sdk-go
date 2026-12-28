package custd_test

import (
	"encoding/base64"
	"testing"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
)

func TestVerifyNotificationSignatureContract(t *testing.T) {
	var fixture struct {
		Cases []struct {
			Name             string `json:"name"`
			Secret           string `json:"secret"`
			Header           string `json:"header"`
			Timestamp        string `json:"timestamp"`
			BodyBase64       string `json:"bodyBase64"`
			NowUnix          int64  `json:"nowUnix"`
			ToleranceSeconds int64  `json:"toleranceSeconds"`
			Valid            bool   `json:"valid"`
		} `json:"cases"`
	}
	readGatewayFixture(t, "custd-notification-signature.json", &fixture)
	if len(fixture.Cases) == 0 {
		t.Fatal("the fixture has no cases")
	}
	for _, test := range fixture.Cases {
		body, err := base64.StdEncoding.DecodeString(test.BodyBase64)
		if err != nil {
			t.Fatal(err)
		}
		got := custd.VerifyNotificationSignature(custd.NotificationSignatureInput{
			Secret: test.Secret, Header: test.Header, Timestamp: test.Timestamp, Body: body,
			Now: time.Unix(test.NowUnix, 0), Tolerance: time.Duration(test.ToleranceSeconds) * time.Second,
		})
		if got != test.Valid {
			t.Errorf("%s: got %v", test.Name, got)
		}
	}
	if custd.NotificationSignatureHeader != "X-Custd-Signature" || custd.NotificationTimestampHeader != "X-Custd-Timestamp" {
		t.Error("the header names do not match what Custd sends")
	}
}
