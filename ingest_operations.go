package custd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// SendEvent sends one event and waits for its acknowledgement, without the
// local queue or automatic retry. An answer that names another event is refused.
func (c *CustdClient) SendEvent(ctx context.Context, event EventEnvelope) (*EventIngestReceipt, error) {
	events, err := c.prepareConfirmedEvents([]EventEnvelope{event})
	if err != nil {
		return nil, err
	}
	out, err := callFor[EventIngestReceipt](ctx, c, apiCall{
		surface: plainSurface, method: http.MethodPost, path: "/api/v1/events", body: events[0],
	})
	if err != nil {
		return nil, err
	}
	if !out.Success || out.EventUUID != events[0].EventUUID {
		return nil, validationErrorf("custd: event response does not acknowledge the sent event")
	}
	return out, nil
}

// SiteCollectorConfig is a site's public browser write key and the allowed
// origin the collector checks it against.
type SiteCollectorConfig struct {
	WriteKey string
	Origin   string
}

// CollectEvent sends one browser event with a site's public write key. It
// carries none of the client's own credentials.
func (c *CustdClient) CollectEvent(
	ctx context.Context, site SiteCollectorConfig, event EventEnvelope,
) (*EventIngestReceipt, error) {
	events, err := c.prepareConfirmedEvents([]EventEnvelope{event})
	if err != nil {
		return nil, err
	}
	var out EventIngestReceipt
	if err := c.collect(ctx, site, "/api/v1/collect/events", events[0], &out); err != nil {
		return nil, err
	}
	if !out.Success || out.EventUUID != events[0].EventUUID {
		return nil, validationErrorf("custd: collector response does not acknowledge the sent event")
	}
	return &out, nil
}

// CollectEvents sends a batch of browser events with a site's public write key
// and returns each event's outcome. Partial rejection is a valid answer.
func (c *CustdClient) CollectEvents(
	ctx context.Context, site SiteCollectorConfig, request SendEventsRequest,
) (*SendEventsResponse, error) {
	events, err := c.prepareConfirmedEvents(request.Events)
	if err != nil {
		return nil, err
	}
	var out SendEventsResponse
	if err := c.collect(ctx, site, "/api/v1/collect/events/batch", eventBatchRequest{Events: events}, &out); err != nil {
		return nil, err
	}
	if err := validateConfirmedEventResults(events, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *CustdClient) collect(ctx context.Context, site SiteCollectorConfig, path string, payload, out any) error {
	if !strings.HasPrefix(site.WriteKey, "site_pk_") || strings.TrimSpace(site.Origin) == "" {
		return fmt.Errorf("custd: collector requires a site_pk_ write key and an allowed origin")
	}
	headers := map[string]string{"Authorization": "Bearer " + site.WriteKey, "Origin": site.Origin}
	return c.postWithSiteKey(ctx, path, headers, payload, out)
}

// postWithSiteKey posts JSON whose only authority is the site key in headers, never the client's
// own credentials.
func (c *CustdClient) postWithSiteKey(
	ctx context.Context, path string, headers map[string]string, payload, out any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("custd: encode collector request: %w", err)
	}
	request := map[string]string{"Content-Type": "application/json", "X-Custd-Sdk": sdkIdentity}
	for name, value := range headers {
		request[name] = value
	}
	response, err := c.requestApplication(ctx, &bufferedRequest{
		Method: http.MethodPost, URL: strings.TrimRight(c.config.BaseURL, "/") + path, Body: body, Headers: request,
	})
	if err != nil {
		return err
	}
	if err := c.checkStatus(response.StatusCode, response.Body); err != nil {
		return err
	}
	if err := unmarshalResponse(response.Body, out); err != nil {
		return validationWrap("custd: decode collector response", err)
	}
	return nil
}
