package custd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// SubjectExportDownload describes a subject export bundle written by Download,
// after its length and SHA-256 matched the server's integrity headers.
type SubjectExportDownload struct {
	ContentType    string
	ChecksumSHA256 string
	ByteSize       int64
	Metadata       ResponseMetadata
}

// Download streams the decrypted export bundle into w, verified the same way as an offboarding
// download. Scope names the artifact: SubjectExportScopeAccess or SubjectExportScopePortability.
// An expired export is a 410 problem: request a new export. On error w may hold a partial or
// unverified bundle, which the caller must discard.
func (c *SubjectExportAdminClient) Download(
	ctx context.Context, requestID string, scope SubjectExportScope, w io.Writer,
) (*SubjectExportDownload, error) {
	file, err := c.admin.client.openDownload(ctx, apiCall{
		surface: adminSurface, method: http.MethodGet, path: "/api/v1/admin/subject-exports/{requestId}/download",
		actingCompany: true,
		values:        []string{requestID}, query: url.Values{"scope": queryText(scope)}, needs: []string{"scope"},
	}, "subject export download")
	if err != nil {
		return nil, err
	}
	verified, err := writeVerifiedDownload(file, w, "subject export download")
	if closeErr := file.body.Close(); err == nil && closeErr != nil {
		return nil, fmt.Errorf("custd: close subject export download: %w", closeErr)
	}
	if err != nil {
		return nil, err
	}
	return &SubjectExportDownload{
		ContentType: verified.contentType, ChecksumSHA256: verified.checksumSHA256,
		ByteSize: verified.byteSize, Metadata: file.metadata,
	}, nil
}

// AuditExportFormat is the file format an audit export is served in.
type AuditExportFormat string

const (
	AuditExportFormatCSV  AuditExportFormat = "csv"
	AuditExportFormatJSON AuditExportFormat = "json"
)

// AuditExport describes an audit export ExportEvents wrote: the media type the server served,
// the bytes written and the answer's request id.
type AuditExport struct {
	ContentType string
	ByteSize    int64
	Metadata    ResponseMetadata
}

// ExportEvents streams the audit events matching opts into w in the given format, JSON when
// empty. On error w may hold a partial export.
func (c *AuditAdminClient) ExportEvents(
	ctx context.Context, opts AuditListOptions, format AuditExportFormat, w io.Writer,
) (*AuditExport, error) {
	if format == "" {
		format = AuditExportFormatJSON
	}
	if format != AuditExportFormatCSV && format != AuditExportFormatJSON {
		return nil, fmt.Errorf("custd: audit export format must be csv or json")
	}
	params := auditFilterParams(opts)
	params.Set("format", string(format))
	file, err := c.admin.client.openDownload(ctx, apiCall{
		surface: adminSurface, method: http.MethodGet, path: "/api/v1/admin/audit/events/export", query: params,
		actingCompany: true,
	}, "audit export")
	if err != nil {
		return nil, err
	}
	written, copyErr := io.Copy(w, file.body)
	if err := errors.Join(copyErr, file.body.Close()); err != nil {
		return nil, fmt.Errorf("custd: stream audit export: %w", err)
	}
	return &AuditExport{ContentType: file.header.Get("Content-Type"), ByteSize: written, Metadata: file.metadata}, nil
}

// OffboardingDownload describes the bundle Download wrote and the integrity it verified: the
// declared length and SHA-256 both matched the bytes written.
type OffboardingDownload struct {
	ContentType    string
	ChecksumSHA256 string
	ByteSize       int64
	Metadata       ResponseMetadata
}

// Download streams the authenticated export bundle into w, hashing it as it copies. It refuses a
// response without valid Content-Length and X-Checksum-SHA256 headers before writing anything,
// and fails when the bytes written do not match them. On error w may hold a partial or
// unverified bundle, which the caller must discard.
func (c *OffboardingAdminClient) Download(
	ctx context.Context, requestUUID string, w io.Writer,
) (*OffboardingDownload, error) {
	file, err := c.admin.client.openDownload(ctx, apiCall{
		surface: plainSurface, method: http.MethodGet, path: "/api/v1/admin/offboarding/requests/{requestUuid}/download",
		values: []string{requestUUID},
	}, "offboarding download")
	if err != nil {
		return nil, err
	}
	verified, err := writeVerifiedDownload(file, w, "offboarding download")
	if closeErr := file.body.Close(); err == nil && closeErr != nil {
		return nil, fmt.Errorf("custd: close offboarding download: %w", closeErr)
	}
	if err != nil {
		return nil, err
	}
	return &OffboardingDownload{
		ContentType: verified.contentType, ChecksumSHA256: verified.checksumSHA256,
		ByteSize: verified.byteSize, Metadata: file.metadata,
	}, nil
}

// verifiedDownload is a file download whose length and SHA-256 matched the server's headers.
type verifiedDownload struct {
	contentType    string
	checksumSHA256 string
	byteSize       int64
}

// writeVerifiedDownload copies a file download into w, refusing a response without valid
// Content-Length and X-Checksum-SHA256 headers before writing anything, and failing when the
// bytes written do not match them.
func writeVerifiedDownload(file *download, w io.Writer, label string) (verifiedDownload, error) {
	declared, err := strconv.ParseInt(strings.TrimSpace(file.header.Get("Content-Length")), 10, 64)
	if err != nil || declared < 0 {
		return verifiedDownload{}, fmt.Errorf("custd: %s content length is invalid", label)
	}
	checksum := strings.ToLower(strings.TrimSpace(file.header.Get("X-Checksum-SHA256")))
	if decoded, err := hex.DecodeString(checksum); err != nil || len(decoded) != sha256.Size {
		return verifiedDownload{}, fmt.Errorf("custd: %s checksum header is invalid", label)
	}
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(w, hash), io.LimitReader(file.body, declared+1))
	if err != nil {
		return verifiedDownload{}, fmt.Errorf("custd: stream %s: %w", label, err)
	}
	if written != declared {
		return verifiedDownload{}, fmt.Errorf("custd: %s content length mismatch", label)
	}
	if checksum != hex.EncodeToString(hash.Sum(nil)) {
		return verifiedDownload{}, fmt.Errorf("custd: %s checksum mismatch", label)
	}
	return verifiedDownload{contentType: file.header.Get("Content-Type"), checksumSHA256: checksum, byteSize: written}, nil
}

func auditFilterParams(opts AuditListOptions) url.Values {
	params := url.Values{}
	if opts.Scope != "" {
		params.Set("scope", string(opts.Scope))
	}
	if opts.CompanySlug != "" {
		params.Set("companySlug", opts.CompanySlug)
	}
	if opts.AffectedTenantSlug != "" {
		params.Set("affectedTenantSlug", opts.AffectedTenantSlug)
	}
	if opts.Since != "" {
		params.Set("since", opts.Since)
	}
	if opts.Until != "" {
		params.Set("until", opts.Until)
	}
	if opts.ActorKind != "" {
		params.Set("actorKind", opts.ActorKind)
	}
	if opts.ActorReference != "" {
		params.Set("actorReference", opts.ActorReference)
	}
	if opts.Action != "" {
		params.Set("action", opts.Action)
	}
	if opts.ResourceType != "" {
		params.Set("resourceType", opts.ResourceType)
	}
	if opts.ResourceID != "" {
		params.Set("resourceId", opts.ResourceID)
	}
	if opts.Outcome != "" {
		params.Set("outcome", string(opts.Outcome))
	}
	if opts.CorrelationID != "" {
		params.Set("correlationId", opts.CorrelationID)
	}
	if opts.EnvironmentID != "" {
		params.Set("environmentId", opts.EnvironmentID)
	}
	if opts.ChangesOnly {
		params.Set("changesOnly", "true")
	}
	return params
}
