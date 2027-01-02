package custd_test

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
)

type visitorFixture struct {
	Cases []struct {
		Name          string  `json:"name"`
		PublicKey     string  `json:"publicKey"`
		EnvironmentID string  `json:"environmentId"`
		Header        string  `json:"header"`
		NowUnix       int64   `json:"nowUnix"`
		Address       *string `json:"address"`
	} `json:"cases"`
	Forwarded []struct {
		Name              string  `json:"name"`
		ForwardedFor      string  `json:"forwardedFor"`
		TrustedProxyCIDRs string  `json:"trustedProxyCidrs"`
		Address           *string `json:"address"`
	} `json:"forwarded"`
}

func loadVisitorFixture(t *testing.T) visitorFixture {
	t.Helper()
	var fixture visitorFixture
	raw, err := os.ReadFile("../contract-fixtures/custd-visitor-address.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if len(fixture.Cases) == 0 || len(fixture.Forwarded) == 0 {
		t.Fatal("empty visitor address fixture")
	}
	return fixture
}

func assertVisitorAddress(t *testing.T, address string, ok bool, want *string) {
	t.Helper()
	if ok != (want != nil) || (want != nil && address != *want) || (want == nil && address != "") {
		t.Fatalf("got (%q, %v), want %v", address, ok, want)
	}
}

func TestVerifyVisitorAddressSharedContract(t *testing.T) {
	for _, c := range loadVisitorFixture(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			address, ok := custd.VerifyVisitorAddress(custd.VisitorAddressInput{
				PublicKey: c.PublicKey, EnvironmentID: c.EnvironmentID, Header: c.Header, Now: time.Unix(c.NowUnix, 0),
			})
			assertVisitorAddress(t, address, ok, c.Address)
		})
	}
}

func TestForwardedVisitorAddressSharedContract(t *testing.T) {
	for _, c := range loadVisitorFixture(t).Forwarded {
		t.Run(c.Name, func(t *testing.T) {
			address, ok := custd.ForwardedVisitorAddress(c.ForwardedFor, c.TrustedProxyCIDRs)
			assertVisitorAddress(t, address, ok, c.Address)
		})
	}
}
