package custd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const maxReportExportDownloadBytes = 64 << 20

// ReportExportDownload is a downloaded artifact together with the integrity metadata the server
// declares beside it. Without the checksum a caller can store bytes it cannot verify later, which
// is the difference between a durable artifact and a hopeful one.
type ReportExportDownload struct {
	Body      []byte
	MediaType string
	SHA256    string
}

// artifactChecksumHeader carries the server's SHA-256 of the artifact body.
const artifactChecksumHeader = "X-Content-Sha256"

// DownloadExport returns only the artifact bytes.
func (r *ReportingClient) DownloadExport(ctx context.Context, exportID, artifactID string) ([]byte, error) {
	artifact, err := r.DownloadExportArtifact(ctx, exportID, artifactID)
	if err != nil {
		return nil, err
	}
	return artifact.Body, nil
}

// DownloadExportArtifact returns the artifact bytes with the media type and checksum the server
// declared, so the caller can record and re-verify what it stored.
func (r *ReportingClient) DownloadExportArtifact(
	ctx context.Context, exportID, artifactID string,
) (*ReportExportDownload, error) {
	if !preparedDataUUIDPattern.MatchString(exportID) || !preparedDataUUIDPattern.MatchString(artifactID) {
		return nil, fmt.Errorf("custd: exportId and artifactId must be UUIDs")
	}
	path := "/api/v1/reporting/exports/" + url.PathEscape(exportID) + "/artifacts/" + url.PathEscape(artifactID)
	resp, err := send(ctx, r.client.httpClient, &bufferedRequest{
		Method: http.MethodGet, URL: strings.TrimRight(r.client.config.BaseURL, "/") + path, Headers: r.client.headers(false),
	})
	if err != nil {
		return nil, fmt.Errorf("custd: report export download failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReportExportDownloadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("custd: read report export download: %w", err)
	}
	recordMetadata(ctx, resp.Header.Get(requestIDHeader))
	if err := r.client.checkStatus(resp.StatusCode, body); err != nil {
		return nil, err
	}
	bounded, err := boundedReportExportBytes(body)
	if err != nil {
		return nil, err
	}
	return &ReportExportDownload{
		Body:      bounded,
		MediaType: resp.Header.Get("Content-Type"),
		SHA256:    resp.Header.Get(artifactChecksumHeader),
	}, nil
}

func boundedReportExportBytes(body []byte) ([]byte, error) {
	if len(body) > maxReportExportDownloadBytes {
		return nil, fmt.Errorf("custd: report export download exceeds 64 MiB")
	}
	return body, nil
}
