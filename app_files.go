package custd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	filesAPIBasePath        = "/api/v1/files"
	maxIdempotencyLookupLen = 500
	defaultBulkImportWorker = 4
)

// UploadFileOptions configures metadata and integrity headers for UploadFile.
type UploadFileOptions struct {
	Profile             string
	Filename            string
	DeclaredContentType string
	IdempotencyKey      string
	SHA256Hex           string
}

// ReplaceFileContentOptions configures metadata and integrity headers for ReplaceFileContent.
type ReplaceFileContentOptions struct {
	Filename            string
	DeclaredContentType string
	SHA256Hex           string
}

// DownloadFileOptions configures optional assertions and authentication for DownloadFile.
type DownloadFileOptions struct {
	OrganisationID    string
	EnvironmentID     string
	SendAuthorization bool
}

// FileDownload holds an unread streamed file or export archive response body.
type FileDownload struct {
	Body               io.ReadCloser
	ContentType        string
	ContentDisposition string
	Metadata           ResponseMetadata
}

// BulkImportItem describes one local file to import idempotently via BulkImportFiles.
type BulkImportItem struct {
	IdempotencyKey string
	Filename       string
	ContentType    string
	Profile        string
	Open           func() (io.ReadCloser, error)
	SHA256Hex      string
}

// BulkImportOptions tunes BulkImportFiles execution.
type BulkImportOptions struct {
	Concurrency int
}

// BulkImportFailure records one item that failed to open or upload during BulkImportFiles.
type BulkImportFailure struct {
	IdempotencyKey string
	Filename       string
	Err            error
}

// BulkImportResult summarizes a BulkImportFiles run.
type BulkImportResult struct {
	Uploaded int
	Skipped  int
	Failed   []BulkImportFailure
	Duration time.Duration
}

// UploadFile uploads raw file content for an organisation.
func (f *FilesClient) UploadFile(
	ctx context.Context, orgID string, content io.Reader, opts UploadFileOptions,
) (*FileRecord, error) {
	if strings.TrimSpace(orgID) == "" {
		return nil, validationErrorf("custd: files upload needs an organisation ID")
	}
	if content == nil {
		return nil, validationErrorf("custd: files upload needs a content reader")
	}
	body, err := io.ReadAll(content)
	if err != nil {
		return nil, fmt.Errorf("custd: read upload content: %w", err)
	}
	return callFor[FileRecord](ctx, f.client, apiCall{
		surface: filesSurface, method: http.MethodPost, path: "/api/v1/files/organisations/{organisationId}/files",
		values: []string{orgID},
		query: url.Values{
			"profile": queryText(opts.Profile), "filename": queryText(opts.Filename),
			"declaredContentType": queryText(opts.DeclaredContentType),
		},
		headers: map[string]string{idempotencyKeyHeader: opts.IdempotencyKey, "X-Content-SHA256": opts.SHA256Hex},
		body:    rawBody{"application/octet-stream", body},
	})
}

// ReplaceFileContent replaces an existing file's content bytes.
func (f *FilesClient) ReplaceFileContent(
	ctx context.Context, orgID, fileID string, content io.Reader, opts ReplaceFileContentOptions,
) (*FileRecord, error) {
	if strings.TrimSpace(orgID) == "" || strings.TrimSpace(fileID) == "" {
		return nil, validationErrorf("custd: files replace content needs organisation and file IDs")
	}
	if content == nil {
		return nil, validationErrorf("custd: files replace content needs a content reader")
	}
	body, err := io.ReadAll(content)
	if err != nil {
		return nil, fmt.Errorf("custd: read replacement content: %w", err)
	}
	return callFor[FileRecord](ctx, f.client, apiCall{
		surface: filesSurface, method: http.MethodPut,
		path:    "/api/v1/files/organisations/{organisationId}/files/{fileId}/content",
		values:  []string{orgID, fileID},
		query:   url.Values{"filename": queryText(opts.Filename), "declaredContentType": queryText(opts.DeclaredContentType)},
		headers: map[string]string{"X-Content-SHA256": opts.SHA256Hex},
		body:    rawBody{"application/octet-stream", body},
	})
}

// DownloadFile streams a file addressed by a signed download grant token.
// Authorization is sent only when opts.SendAuthorization is true.
func (f *FilesClient) DownloadFile(
	ctx context.Context, grantToken string, opts DownloadFileOptions,
) (*FileDownload, error) {
	if strings.TrimSpace(grantToken) == "" {
		return nil, validationErrorf("custd: files download needs a grant token")
	}
	q := url.Values{}
	if opts.OrganisationID != "" {
		q.Set("organisationId", opts.OrganisationID)
	}
	if opts.EnvironmentID != "" {
		q.Set("environmentId", opts.EnvironmentID)
	}
	path := filesAPIBasePath + "/downloads/" + url.PathEscape(grantToken)
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	headers := map[string]string{"X-Custd-Sdk": sdkIdentity}
	if opts.SendAuthorization && f.client.config.APIKey != "" {
		headers["Authorization"] = "Bearer " + f.client.config.APIKey
	}
	if f.client.config.ClientLabel != "" {
		headers[clientLabelHeader] = f.client.config.ClientLabel
	}
	if f.client.config.CommandLabel != "" {
		headers[commandLabelHeader] = f.client.config.CommandLabel
	}
	return filesOpenStream(ctx, f.client, path, headers, "file download")
}

// ExportOrganisationFiles streams an organisation's files as a deterministic .tar.gz archive.
func (f *FilesClient) ExportOrganisationFiles(ctx context.Context, orgID string) (*FileDownload, error) {
	if strings.TrimSpace(orgID) == "" {
		return nil, validationErrorf("custd: files export needs an organisation ID")
	}
	return filesOpenStream(ctx, f.client, filesAPIBasePath+"/organisations/"+url.PathEscape(orgID)+"/export", f.client.headers(false), "organisation files export")
}

// BulkImportFiles checks existing idempotency keys in batches of up to 500, skips matches,
// and uploads remaining items with bounded concurrency (default 4).
func (f *FilesClient) BulkImportFiles(
	ctx context.Context, orgID string, items []BulkImportItem, opts ...BulkImportOptions,
) (*BulkImportResult, error) {
	if strings.TrimSpace(orgID) == "" {
		return nil, validationErrorf("custd: bulk import needs an organisation ID")
	}
	started := time.Now()
	result := &BulkImportResult{}
	if len(items) == 0 {
		result.Duration = time.Since(started)
		return result, nil
	}

	existing, err := f.lookupExistingIdempotencyKeys(ctx, orgID, items)
	if err != nil {
		return nil, err
	}

	pending := make([]BulkImportItem, 0, len(items))
	for _, item := range items {
		if item.IdempotencyKey != "" && existing[item.IdempotencyKey] {
			result.Skipped++
			continue
		}
		pending = append(pending, item)
	}

	workers := defaultBulkImportWorker
	if len(opts) > 0 && opts[0].Concurrency > 0 {
		workers = opts[0].Concurrency
	}
	if workers > len(pending) {
		workers = len(pending)
	}

	if workers > 0 {
		f.runBulkUploads(ctx, orgID, pending, workers, result)
	}
	result.Duration = time.Since(started)
	return result, nil
}

func (f *FilesClient) lookupExistingIdempotencyKeys(
	ctx context.Context, orgID string, items []BulkImportItem,
) (map[string]bool, error) {
	seen := make(map[string]bool, len(items))
	keys := make([]string, 0, len(items))
	for _, item := range items {
		if item.IdempotencyKey == "" || seen[item.IdempotencyKey] {
			continue
		}
		seen[item.IdempotencyKey] = true
		keys = append(keys, item.IdempotencyKey)
	}
	existing := make(map[string]bool, len(keys))
	for start := 0; start < len(keys); start += maxIdempotencyLookupLen {
		end := start + maxIdempotencyLookupLen
		if end > len(keys) {
			end = len(keys)
		}
		resp, err := f.LookupIdempotencyKeys(ctx, orgID, LookupIdempotencyKeysRequest{
			Keys: keys[start:end],
		})
		if err != nil {
			return nil, err
		}
		for _, match := range resp.Matches {
			existing[match.IdempotencyKey] = true
		}
	}
	return existing, nil
}

func (f *FilesClient) runBulkUploads(
	ctx context.Context, orgID string, pending []BulkImportItem, workers int, result *BulkImportResult,
) {
	jobs := make(chan BulkImportItem, len(pending))
	for _, item := range pending {
		jobs <- item
	}
	close(jobs)

	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for item := range jobs {
				err := f.uploadBulkItem(ctx, orgID, item)
				mu.Lock()
				if err != nil {
					result.Failed = append(result.Failed, BulkImportFailure{
						IdempotencyKey: item.IdempotencyKey,
						Filename:       item.Filename,
						Err:            err,
					})
				} else {
					result.Uploaded++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
}

func (f *FilesClient) uploadBulkItem(ctx context.Context, orgID string, item BulkImportItem) error {
	if item.Open == nil {
		return validationErrorf("custd: bulk import item %q has nil Open callback", item.Filename)
	}
	reader, err := item.Open()
	if err != nil {
		return fmt.Errorf("open %q: %w", item.Filename, err)
	}
	defer func() { _ = reader.Close() }()
	_, err = f.UploadFile(ctx, orgID, reader, UploadFileOptions{
		Profile:             item.Profile,
		Filename:            item.Filename,
		DeclaredContentType: item.ContentType,
		IdempotencyKey:      item.IdempotencyKey,
		SHA256Hex:           item.SHA256Hex,
	})
	return err
}

func filesOpenStream(
	ctx context.Context, client *CustdClient, path string, headers map[string]string, label string,
) (*FileDownload, error) {
	resp, err := client.sendStream(ctx, &bufferedRequest{
		Method:  http.MethodGet,
		URL:     strings.TrimRight(client.config.BaseURL, "/") + path,
		Headers: headers,
	})
	if err != nil {
		return nil, fmt.Errorf("custd: %s failed: %w", label, err)
	}
	metadata := ResponseMetadata{RequestID: resp.Header.Get(requestIDHeader)}
	recordMetadata(ctx, metadata.RequestID)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, readErr := readResponseBody(resp.Body)
		if readErr != nil {
			return nil, fmt.Errorf("custd: read %s response: %w", label, readErr)
		}
		return nil, client.checkStatus(resp.StatusCode, body)
	}
	return &FileDownload{
		Body:               resp.Body,
		ContentType:        resp.Header.Get("Content-Type"),
		ContentDisposition: resp.Header.Get("Content-Disposition"),
		Metadata:           metadata,
	}, nil
}
