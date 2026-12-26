package custd

import (
	"context"
	"slices"
	"strings"
)

// MobileErrorKeyHeader carries a site's mobile error intake key.
const MobileErrorKeyHeader = "X-Custd-Mobile-Key"

// CaptureMobileError reports one pre-sign-in mobile error with a site's site_mk_ intake key. It
// carries none of the client's own credentials. The server accepts the javascript, react-native,
// ios and android platforms and needs at least one frame. It accepts no message and
// no InApp, so neither is sent: every frame of a mobile app counts as its own code.
func (c *CustdClient) CaptureMobileError(
	ctx context.Context, mobileKey string, event ErrorCaptureEvent,
) (*MobileErrorReceipt, error) {
	key := strings.TrimSpace(mobileKey)
	if !strings.HasPrefix(key, "site_mk_") {
		return nil, validationErrorf("custd: mobile error intake requires a site_mk_ key")
	}
	event.Message = ""
	event.Frames = slices.Clone(event.Frames)
	for i := range event.Frames {
		event.Frames[i].InApp = nil
	}
	var out MobileErrorReceipt
	headers := map[string]string{MobileErrorKeyHeader: key}
	if err := c.postWithSiteKey(ctx, "/api/v1/errors/mobile/intake", headers, event, &out); err != nil {
		return nil, err
	}
	if !out.Accepted {
		return nil, validationErrorf("custd: mobile error intake did not accept the report")
	}
	return &out, nil
}
