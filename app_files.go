package custd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	filesAPIBasePath        = "/api/v1/files"
	maxIdempotencyLookupLen = 500
	defaultBulkImportWorker = 4
)

// FilesClient manages private organisation files, download grants, quotas, exports,
// resumable bulk imports, and environment-scoped client S3 buckets.
type FilesClient struct {
	client *CustdClient
}

// FileRecord describes a private organisation file and its current version metadata.
type FileRecord struct {
	FileID              string    `json:"fileId"`
	CurrentVersionID    string    `json:"currentVersionId"`
	Profile             string    `json:"profile"`
	CreatedBySubject    string    `json:"createdBySubject"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
	CompanyID           string    `json:"companyId"`
	ProjectID           string    `json:"projectId"`
	EnvironmentID       string    `json:"environmentId"`
	OrganisationID      string    `json:"organisationId"`
	OriginalFilename    string    `json:"originalFilename"`
	ByteSize            int64     `json:"byteSize"`
	SHA256Hex           string    `json:"sha256Hex"`
	DeclaredContentType string    `json:"declaredContentType"`
	DetectedContentType string    `json:"detectedContentType"`
}

// ListFilesOptions holds optional profile filtering and pagination for ListFiles.
type ListFilesOptions struct {
	Profile string
	Limit   int64
	Offset  int64
}

// ListFilesResponse holds one page of private organisation files.
type ListFilesResponse struct {
	Files []FileRecord `json:"files"`
	Total int64        `json:"total"`
}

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

// CreateDownloadGrantRequest requests a short-lived signed download grant for a file.
type CreateDownloadGrantRequest struct {
	Disposition string `json:"disposition"`
	TTLSeconds  int64  `json:"ttlSeconds"`
}

// FileDownloadGrant holds a signed download grant token and relative URL.
type FileDownloadGrant struct {
	GrantToken  string    `json:"grantToken"`
	DownloadURL string    `json:"downloadUrl"`
	Disposition string    `json:"disposition"`
	ExpiresAt   time.Time `json:"expiresAt"`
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

// FileUsageRecord reports organisation storage consumption and package-bounded limits.
type FileUsageRecord struct {
	CompanyID       string `json:"companyId"`
	EnvironmentID   string `json:"environmentId"`
	OrganisationID  string `json:"organisationId"`
	UsedBytes       int64  `json:"usedBytes"`
	FileCount       int64  `json:"fileCount"`
	MaxBytes        int64  `json:"maxBytes"`
	MaxFiles        int64  `json:"maxFiles"`
	PackageMaxBytes int64  `json:"packageMaxBytes"`
	PackageMaxFiles int64  `json:"packageMaxFiles"`
}

// SetFileQuotaRequest updates an organisation's storage quota within package bounds.
type SetFileQuotaRequest struct {
	MaxBytes int64 `json:"maxBytes"`
	MaxFiles int64 `json:"maxFiles"`
}

// LookupIdempotencyKeysRequest queries active files by idempotency key.
type LookupIdempotencyKeysRequest struct {
	Keys []string `json:"keys"`
}

// IdempotencyFileMatch pairs one matched idempotency key with its existing file record.
type IdempotencyFileMatch struct {
	IdempotencyKey string     `json:"idempotencyKey"`
	File           FileRecord `json:"file"`
}

// LookupIdempotencyKeysResponse holds matched idempotency keys for an organisation.
type LookupIdempotencyKeysResponse struct {
	Matches []IdempotencyFileMatch `json:"matches"`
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
	q := url.Values{}
	if opts.Profile != "" {
		q.Set("profile", opts.Profile)
	}
	if opts.Filename != "" {
		q.Set("filename", opts.Filename)
	}
	if opts.DeclaredContentType != "" {
		q.Set("declaredContentType", opts.DeclaredContentType)
	}
	path := filesOrgPath(orgID) + "/files"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	extra := map[string]string{"Content-Type": "application/octet-stream"}
	if opts.IdempotencyKey != "" {
		extra["Idempotency-Key"] = opts.IdempotencyKey
	}
	if opts.SHA256Hex != "" {
		extra["X-Content-SHA256"] = opts.SHA256Hex
	}
	var out FileRecord
	if err := filesSendRaw(ctx, f.client, http.MethodPost, path, body, extra, &out); err != nil {
		return nil, err
	}
	return &out, nil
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
	q := url.Values{}
	if opts.Filename != "" {
		q.Set("filename", opts.Filename)
	}
	if opts.DeclaredContentType != "" {
		q.Set("declaredContentType", opts.DeclaredContentType)
	}
	path := filesOrgPath(orgID) + "/files/" + url.PathEscape(fileID) + "/content"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	extra := map[string]string{"Content-Type": "application/octet-stream"}
	if opts.SHA256Hex != "" {
		extra["X-Content-SHA256"] = opts.SHA256Hex
	}
	var out FileRecord
	if err := filesSendRaw(ctx, f.client, http.MethodPut, path, body, extra, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListFiles lists private files for an organisation with optional profile filter and pagination.
func (f *FilesClient) ListFiles(
	ctx context.Context, orgID string, opts ListFilesOptions,
) (*ListFilesResponse, error) {
	if strings.TrimSpace(orgID) == "" {
		return nil, validationErrorf("custd: files list needs an organisation ID")
	}
	q := url.Values{}
	if opts.Profile != "" {
		q.Set("profile", opts.Profile)
	}
	if opts.Limit > 0 {
		q.Set("limit", strconv.FormatInt(opts.Limit, 10))
	}
	if opts.Offset > 0 {
		q.Set("offset", strconv.FormatInt(opts.Offset, 10))
	}
	path := filesOrgPath(orgID) + "/files"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return filesCallJSON[ListFilesResponse](ctx, f.client, http.MethodGet, path, nil)
}

// GetFile fetches metadata for one private organisation file.
func (f *FilesClient) GetFile(ctx context.Context, orgID, fileID string) (*FileRecord, error) {
	if strings.TrimSpace(orgID) == "" || strings.TrimSpace(fileID) == "" {
		return nil, validationErrorf("custd: files get needs organisation and file IDs")
	}
	path := filesOrgPath(orgID) + "/files/" + url.PathEscape(fileID)
	return filesCallJSON[FileRecord](ctx, f.client, http.MethodGet, path, nil)
}

// CreateDownloadGrant creates a short-lived signed download grant for a file.
func (f *FilesClient) CreateDownloadGrant(
	ctx context.Context, orgID, fileID string, req CreateDownloadGrantRequest,
) (*FileDownloadGrant, error) {
	if strings.TrimSpace(orgID) == "" || strings.TrimSpace(fileID) == "" {
		return nil, validationErrorf("custd: files grant needs organisation and file IDs")
	}
	path := filesOrgPath(orgID) + "/files/" + url.PathEscape(fileID) + "/grants"
	return filesCallJSON[FileDownloadGrant](ctx, f.client, http.MethodPost, path, req)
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

// DeleteFile deletes a private organisation file.
func (f *FilesClient) DeleteFile(ctx context.Context, orgID, fileID string) error {
	if strings.TrimSpace(orgID) == "" || strings.TrimSpace(fileID) == "" {
		return validationErrorf("custd: files delete needs organisation and file IDs")
	}
	path := filesOrgPath(orgID) + "/files/" + url.PathEscape(fileID)
	_, _, err := f.client.exchangeChecked(ctx, "files request", &bufferedRequest{
		Method:  http.MethodDelete,
		URL:     strings.TrimRight(f.client.config.BaseURL, "/") + path,
		Headers: f.client.headers(false),
	})
	return err
}

// GetFileUsage fetches storage usage and package limits for an organisation.
func (f *FilesClient) GetFileUsage(ctx context.Context, orgID string) (*FileUsageRecord, error) {
	if strings.TrimSpace(orgID) == "" {
		return nil, validationErrorf("custd: files usage needs an organisation ID")
	}
	return filesCallJSON[FileUsageRecord](ctx, f.client, http.MethodGet, filesOrgPath(orgID)+"/usage", nil)
}

// SetFileQuota updates an organisation's storage quota within package bounds.
func (f *FilesClient) SetFileQuota(
	ctx context.Context, orgID string, req SetFileQuotaRequest,
) (*FileUsageRecord, error) {
	if strings.TrimSpace(orgID) == "" {
		return nil, validationErrorf("custd: files quota needs an organisation ID")
	}
	return filesCallJSON[FileUsageRecord](ctx, f.client, http.MethodPut, filesOrgPath(orgID)+"/quota", req)
}

// ExportOrganisationFiles streams an organisation's files as a deterministic .tar.gz archive.
func (f *FilesClient) ExportOrganisationFiles(ctx context.Context, orgID string) (*FileDownload, error) {
	if strings.TrimSpace(orgID) == "" {
		return nil, validationErrorf("custd: files export needs an organisation ID")
	}
	return filesOpenStream(ctx, f.client, filesOrgPath(orgID)+"/export", f.client.headers(false), "organisation files export")
}

// LookupIdempotencyKeys checks which idempotency keys already correspond to active files.
func (f *FilesClient) LookupIdempotencyKeys(
	ctx context.Context, orgID string, req LookupIdempotencyKeysRequest,
) (*LookupIdempotencyKeysResponse, error) {
	if strings.TrimSpace(orgID) == "" {
		return nil, validationErrorf("custd: files lookup idempotency needs an organisation ID")
	}
	path := filesOrgPath(orgID) + "/files/lookup-idempotency"
	return filesCallJSON[LookupIdempotencyKeysResponse](ctx, f.client, http.MethodPost, path, req)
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

func filesOrgPath(orgID string) string {
	return filesAPIBasePath + "/organisations/" + url.PathEscape(orgID)
}

func filesCallJSON[T any](
	ctx context.Context, client *CustdClient, method, path string, payload any,
) (*T, error) {
	body, err := encodeRequestBody(payload, "files")
	if err != nil {
		return nil, err
	}
	_, respBody, err := client.exchangeChecked(ctx, "files request", &bufferedRequest{
		Method:  method,
		URL:     strings.TrimRight(client.config.BaseURL, "/") + path,
		Headers: client.headers(false),
		Body:    body,
	})
	if err != nil {
		return nil, err
	}
	var out T
	if err := unmarshalResponse(respBody, &out); err != nil {
		return nil, fmt.Errorf("custd: decode files response: %w", err)
	}
	return &out, nil
}

func filesSendRaw(
	ctx context.Context, client *CustdClient, method, path string, body []byte, extraHeaders map[string]string, out any,
) error {
	_, respBody, err := client.exchangeChecked(ctx, "files request", &bufferedRequest{
		Method:  method,
		URL:     strings.TrimRight(client.config.BaseURL, "/") + path,
		Headers: client.withCredentials(extraHeaders),
		Body:    body,
	})
	if err != nil {
		return err
	}
	if out == nil || len(respBody) == 0 {
		return nil
	}
	if err := unmarshalResponse(respBody, out); err != nil {
		return fmt.Errorf("custd: decode files response: %w", err)
	}
	return nil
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
