package custd

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	// VisitorAddressHeader carries the visitor's address, signed by Custd, on each request it passes to a hosted app.
	VisitorAddressHeader = "X-Custd-Visitor-Address"
	// VisitorPublicKeyEnv names the value Custd gives a hosted app to check VisitorAddressHeader with.
	VisitorPublicKeyEnv = "CUSTD_VISITOR_PUBLIC_KEY"
	// TrustedProxyCIDRsEnv names the value that lists the platform's proxies, for ForwardedVisitorAddress.
	TrustedProxyCIDRsEnv = "CUSTD_TRUSTED_PROXY_CIDRS"

	visitorSignatureContext = "custd-visitor-address-v1"
)

var visitorAddressPattern = regexp.MustCompile(`^t=(\d{1,15}),ip=([0-9a-fA-F:.]{2,45}),v1=([0-9a-f]{128})$`)

// VisitorAddressInput is the signed visitor address of one request to a hosted app.
type VisitorAddressInput struct {
	// PublicKey is the app's CUSTD_VISITOR_PUBLIC_KEY.
	PublicKey string
	// EnvironmentID is the app's CUSTD_ENVIRONMENT_ID.
	EnvironmentID string
	// Header is the X-Custd-Visitor-Address header exactly as received.
	Header string
	// Tolerance is how far the signed time may be from now, either way. Default 5 minutes.
	Tolerance time.Duration
	// Now is the current time. Default time.Now(). For tests.
	Now time.Time
}

// VerifyVisitorAddress returns the visitor's address when Custd signed it for this environment
// recently. It is false for anything else, including a missing or malformed value.
func VerifyVisitorAddress(input VisitorAddressInput) (string, bool) {
	match := visitorAddressPattern.FindStringSubmatch(input.Header)
	key, err := base64.StdEncoding.DecodeString(input.PublicKey)
	if match == nil || err != nil || len(key) != ed25519.PublicKeySize || input.EnvironmentID == "" {
		return "", false
	}
	signedAt, address := match[1], match[2]
	signature, err := hex.DecodeString(match[3])
	recent := signatureCheck{tolerance: input.Tolerance, now: input.Now}
	if err != nil || !recent.isRecentText(signedAt) {
		return "", false
	}
	message := strings.Join([]string{visitorSignatureContext, input.EnvironmentID, signedAt, address}, "\n")
	if !ed25519.Verify(key, []byte(message), signature) {
		return "", false
	}
	return address, true
}

// ForwardedVisitorAddress reads the visitor's address from X-Forwarded-For: the last entry that is
// not one of the platform's proxies (CUSTD_TRUSTED_PROXY_CIDRS: comma-separated ranges or
// addresses). Entries before it are the caller's own claim and are ignored. It is false when there
// is no such entry, or when an entry or a range cannot be read.
func ForwardedVisitorAddress(forwardedFor, trustedProxyCIDRs string) (string, bool) {
	trusted, ok := parseProxyRanges(trustedProxyCIDRs)
	if !ok {
		return "", false
	}
	for _, entry := range slices.Backward(strings.Split(forwardedFor, ",")) {
		entry = strings.TrimSpace(entry)
		address, err := netip.ParseAddr(entry)
		if err != nil || address.Zone() != "" {
			return "", false
		}
		if !slices.ContainsFunc(trusted, func(proxy netip.Prefix) bool { return proxy.Contains(address) }) {
			return entry, true
		}
	}
	return "", false
}

func parseProxyRanges(list string) ([]netip.Prefix, bool) {
	var ranges []netip.Prefix
	for entry := range strings.SplitSeq(list, ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		if address, err := netip.ParseAddr(entry); err == nil {
			ranges = append(ranges, netip.PrefixFrom(address, address.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, false
		}
		ranges = append(ranges, prefix)
	}
	return ranges, true
}
