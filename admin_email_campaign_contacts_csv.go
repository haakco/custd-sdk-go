package custd

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// CampaignContactCSVRefusal identifies a physical CSV row and an optional field.
type CampaignContactCSVRefusal struct {
	Row    int    `json:"row"`
	Field  string `json:"field,omitempty"`
	Reason string `json:"reason"`
}

type CampaignContactCSVImport struct {
	Imported int                         `json:"imported"`
	Refusals []CampaignContactCSVRefusal `json:"refusals"`
}

type CampaignContactCSVExport struct {
	Content   []byte
	NextAfter string
}

// ImportContactsCSV imports one CSV atomically. A refused batch returns its typed
// refusals alongside the HTTP error. The server does not change email consent.
func (c *CampaignEmailAdminClient) ImportContactsCSV(
	ctx context.Context, companySlug string, content []byte,
) (*CampaignContactCSVImport, error) {
	client := c.admin.client
	response, err := c.exchangeContactsCSV(ctx, &bufferedRequest{
		Method: http.MethodPost, URL: c.contactsCSVURL(companySlug) + "/import", Body: content,
		Headers: client.withCredentials(map[string]string{"Content-Type": "text/csv"}),
	})
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusUnprocessableEntity {
		if err := client.checkStatus(response.StatusCode, response.Body); err != nil {
			return nil, err
		}
	}
	var result CampaignContactCSVImport
	if err := decodeAdminResponse(response.Body, &result); err != nil {
		return nil, err
	}
	return &result, client.checkStatus(response.StatusCode, response.Body)
}

// ExportContactsCSV reads one importable CSV page. Pass NextAfter to continue.
func (c *CampaignEmailAdminClient) ExportContactsCSV(
	ctx context.Context, companySlug, after string,
) (*CampaignContactCSVExport, error) {
	client := c.admin.client
	requestURL := c.contactsCSVURL(companySlug) + "/export"
	if after != "" {
		requestURL += "?" + (url.Values{"after": {after}}).Encode()
	}
	response, err := c.exchangeContactsCSV(ctx, &bufferedRequest{
		Method: http.MethodGet, URL: requestURL,
		Headers: client.withCredentials(map[string]string{"Accept": usageExportAccept}),
	})
	if err != nil {
		return nil, err
	}
	if err := client.checkStatus(response.StatusCode, response.Body); err != nil {
		return nil, err
	}
	return &CampaignContactCSVExport{
		Content: response.Body, NextAfter: response.Header.Get("X-Custd-Next-Cursor"),
	}, nil
}

func (c *CampaignEmailAdminClient) contactsCSVURL(companySlug string) string {
	return strings.TrimRight(c.admin.client.config.BaseURL, "/") + "/api/v1" + campaignContactsPath + url.PathEscape(companySlug)
}

func (c *CampaignEmailAdminClient) exchangeContactsCSV(ctx context.Context, request *bufferedRequest) (*bufferedResponse, error) {
	response, err := c.admin.client.exchange(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("custd: campaign contacts CSV request failed: %w", err)
	}
	recordMetadata(ctx, response.Header.Get(requestIDHeader))
	return response, nil
}
