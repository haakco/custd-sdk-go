package custd

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// FileBucketConnection describes the S3-compatible endpoint details for a client bucket.
type FileBucketConnection struct {
	Endpoint  string `json:"endpoint"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	PathStyle bool   `json:"pathStyle"`
}

// FileBucketUsage reports observed object storage usage for a client bucket.
type FileBucketUsage struct {
	ObservedBytes       *int64  `json:"observedBytes"`
	ObservedObjectCount *int64  `json:"observedObjectCount"`
	ObservedAt          *string `json:"observedAt"`
	Stale               bool    `json:"stale"`
}

// FileBucketVersioning reports declared and applied object versioning state for a client bucket.
type FileBucketVersioning struct {
	Mode                    string `json:"mode"`
	State                   string `json:"state"`
	AppliedMode             string `json:"appliedMode,omitempty"`
	AppliedAt               string `json:"appliedAt,omitempty"`
	AppliedRetentionDays    *int64 `json:"appliedRetentionDays,omitempty"`
	NoncurrentRetentionDays *int64 `json:"noncurrentRetentionDays,omitempty"`
	Error                   string `json:"error,omitempty"`
}

// FileBucket describes a client-facing S3 bucket attached to a project environment.
type FileBucket struct {
	BucketID         string                `json:"bucketId"`
	CompanyID        string                `json:"companyId"`
	ProjectID        string                `json:"projectId"`
	EnvironmentID    string                `json:"environmentId"`
	Name             string                `json:"name"`
	BucketName       string                `json:"bucketName,omitempty"`
	Status           string                `json:"status"`
	StatusMessage    string                `json:"statusMessage,omitempty"`
	Encryption       string                `json:"encryption"`
	CreatedBySubject string                `json:"createdBySubject"`
	MaximumBytes     *int64                `json:"maximumBytes,omitempty"`
	AccessKeyHint    string                `json:"accessKeyHint,omitempty"`
	Connection       *FileBucketConnection `json:"connection,omitempty"`
	Usage            *FileBucketUsage      `json:"usage,omitempty"`
	Versioning       *FileBucketVersioning `json:"versioning,omitempty"`
	CreatedAt        time.Time             `json:"createdAt"`
	UpdatedAt        time.Time             `json:"updatedAt"`
}

// CreateBucketRequest declares a new client-facing S3 bucket for a project environment.
type CreateBucketRequest struct {
	Name                    string `json:"name"`
	Encryption              string `json:"encryption,omitempty"`
	MaximumBytes            *int64 `json:"maximumBytes,omitempty"`
	Versioning              string `json:"versioning,omitempty"`
	NoncurrentRetentionDays *int64 `json:"noncurrentRetentionDays,omitempty"`
}

// ListBucketsResponse holds all client S3 buckets for a project environment.
type ListBucketsResponse struct {
	Buckets []FileBucket `json:"buckets"`
}

// UpdateBucketVersioningRequest updates object versioning and noncurrent retention for a bucket.
type UpdateBucketVersioningRequest struct {
	Versioning              string `json:"versioning"`
	NoncurrentRetentionDays *int64 `json:"noncurrentRetentionDays,omitempty"`
}

// ListBucketVersionsOptions holds optional filters and pagination markers for ListBucketVersions.
type ListBucketVersionsOptions struct {
	Prefix          string
	KeyMarker       string
	VersionIDMarker string
	Limit           int64
}

// BucketObjectVersion describes one object version or delete marker in a client bucket.
type BucketObjectVersion struct {
	Key            string `json:"key"`
	VersionID      string `json:"versionId"`
	IsLatest       bool   `json:"isLatest"`
	IsDeleteMarker bool   `json:"isDeleteMarker"`
	Size           int64  `json:"size"`
	ETag           string `json:"etag,omitempty"`
	LastModified   string `json:"lastModified,omitempty"`
}

// BucketObjectVersionPage holds one page of object versions from a client bucket.
type BucketObjectVersionPage struct {
	Versions            []BucketObjectVersion `json:"versions"`
	Truncated           bool                  `json:"truncated"`
	NextKeyMarker       string                `json:"nextKeyMarker,omitempty"`
	NextVersionIDMarker string                `json:"nextVersionIdMarker,omitempty"`
}

// RestoreBucketObjectRequest restores a historical object version as the current object.
type RestoreBucketObjectRequest struct {
	Key       string `json:"key"`
	VersionID string `json:"versionId"`
	Confirm   bool   `json:"confirm"`
}

// BucketObjectRestoreResult reports the outcome of restoring a historical bucket object version.
type BucketObjectRestoreResult struct {
	Key               string `json:"key"`
	SourceVersionID   string `json:"sourceVersionId"`
	RestoredVersionID string `json:"restoredVersionId,omitempty"`
	ETag              string `json:"etag,omitempty"`
	RestoredAt        string `json:"restoredAt"`
}

// BucketCredentialSummary describes a client bucket credential without exposing its secret key.
type BucketCredentialSummary struct {
	UUID          string  `json:"uuid"`
	AccessKeyHint string  `json:"accessKeyHint"`
	State         string  `json:"state"`
	CreatedAt     string  `json:"createdAt"`
	ActivatedAt   *string `json:"activatedAt"`
	RevokedAt     *string `json:"revokedAt"`
}

// ListBucketCredentialsResponse holds all credentials for a client bucket.
type ListBucketCredentialsResponse struct {
	Credentials []BucketCredentialSummary `json:"credentials"`
}

// IssuedBucketCredential holds a newly issued bucket credential including its one-time secret key.
type IssuedBucketCredential struct {
	CredentialID    string                `json:"credentialId"`
	AccessKeyID     string                `json:"accessKeyId"`
	SecretAccessKey string                `json:"secretAccessKey"`
	AccessKeyHint   string                `json:"accessKeyHint"`
	State           string                `json:"state"`
	CreatedAt       string                `json:"createdAt"`
	Connection      *FileBucketConnection `json:"connection,omitempty"`
}

// String redacts SecretAccessKey so issued credentials cannot leak in formatted output.
func (c IssuedBucketCredential) String() string {
	return fmt.Sprintf("{CredentialID:%s AccessKeyHint:%s State:%s SecretAccessKey:[REDACTED]}",
		c.CredentialID, c.AccessKeyHint, c.State)
}

// LogValue redacts SecretAccessKey so issued credentials cannot leak in structured logs.
func (c IssuedBucketCredential) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("credentialId", c.CredentialID),
		slog.String("accessKeyHint", c.AccessKeyHint),
		slog.String("state", c.State),
		slog.String("secretAccessKey", "[REDACTED]"),
	)
}

// CreateBucket creates a client-facing S3 bucket for a project environment.
func (f *FilesClient) CreateBucket(
	ctx context.Context, envID string, req CreateBucketRequest,
) (*FileBucket, error) {
	if strings.TrimSpace(envID) == "" {
		return nil, validationErrorf("custd: create bucket needs an environment ID")
	}
	return filesCallJSON[FileBucket](ctx, f.client, http.MethodPost, filesEnvBucketsPath(envID), req)
}

// ListBuckets lists client-facing S3 buckets for a project environment.
func (f *FilesClient) ListBuckets(ctx context.Context, envID string) (*ListBucketsResponse, error) {
	if strings.TrimSpace(envID) == "" {
		return nil, validationErrorf("custd: list buckets needs an environment ID")
	}
	return filesCallJSON[ListBucketsResponse](ctx, f.client, http.MethodGet, filesEnvBucketsPath(envID), nil)
}

// GetBucket fetches one client-facing S3 bucket.
func (f *FilesClient) GetBucket(ctx context.Context, envID, bucketID string) (*FileBucket, error) {
	if strings.TrimSpace(envID) == "" || strings.TrimSpace(bucketID) == "" {
		return nil, validationErrorf("custd: get bucket needs environment and bucket IDs")
	}
	return filesCallJSON[FileBucket](ctx, f.client, http.MethodGet, filesBucketPath(envID, bucketID), nil)
}

// DeleteBucket retires a client-facing S3 bucket.
func (f *FilesClient) DeleteBucket(ctx context.Context, envID, bucketID string) error {
	if strings.TrimSpace(envID) == "" || strings.TrimSpace(bucketID) == "" {
		return validationErrorf("custd: delete bucket needs environment and bucket IDs")
	}
	_, _, err := f.client.exchangeChecked(ctx, "files request", &bufferedRequest{
		Method:  http.MethodDelete,
		URL:     strings.TrimRight(f.client.config.BaseURL, "/") + filesBucketPath(envID, bucketID),
		Headers: f.client.headers(false),
	})
	return err
}

// UpdateBucketVersioning updates object versioning settings on a client bucket.
func (f *FilesClient) UpdateBucketVersioning(
	ctx context.Context, envID, bucketID string, req UpdateBucketVersioningRequest,
) (*FileBucket, error) {
	if strings.TrimSpace(envID) == "" || strings.TrimSpace(bucketID) == "" {
		return nil, validationErrorf("custd: update bucket versioning needs environment and bucket IDs")
	}
	path := filesBucketPath(envID, bucketID) + "/versioning"
	return filesCallJSON[FileBucket](ctx, f.client, http.MethodPut, path, req)
}

// ListBucketVersions lists object versions and delete markers in a client bucket.
func (f *FilesClient) ListBucketVersions(
	ctx context.Context, envID, bucketID string, opts ListBucketVersionsOptions,
) (*BucketObjectVersionPage, error) {
	if strings.TrimSpace(envID) == "" || strings.TrimSpace(bucketID) == "" {
		return nil, validationErrorf("custd: list bucket versions needs environment and bucket IDs")
	}
	q := url.Values{}
	if opts.Prefix != "" {
		q.Set("prefix", opts.Prefix)
	}
	if opts.KeyMarker != "" {
		q.Set("keyMarker", opts.KeyMarker)
	}
	if opts.VersionIDMarker != "" {
		q.Set("versionIdMarker", opts.VersionIDMarker)
	}
	if opts.Limit > 0 {
		q.Set("limit", strconv.FormatInt(opts.Limit, 10))
	}
	path := filesBucketPath(envID, bucketID) + "/versions"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return filesCallJSON[BucketObjectVersionPage](ctx, f.client, http.MethodGet, path, nil)
}

// RestoreBucketObject restores a historical object version inside a client bucket.
func (f *FilesClient) RestoreBucketObject(
	ctx context.Context, envID, bucketID string, req RestoreBucketObjectRequest,
) (*BucketObjectRestoreResult, error) {
	if strings.TrimSpace(envID) == "" || strings.TrimSpace(bucketID) == "" {
		return nil, validationErrorf("custd: restore bucket object needs environment and bucket IDs")
	}
	path := filesBucketPath(envID, bucketID) + "/restore"
	return filesCallJSON[BucketObjectRestoreResult](ctx, f.client, http.MethodPost, path, req)
}

// ListBucketCredentials lists credentials issued for a client bucket.
func (f *FilesClient) ListBucketCredentials(
	ctx context.Context, envID, bucketID string,
) (*ListBucketCredentialsResponse, error) {
	if strings.TrimSpace(envID) == "" || strings.TrimSpace(bucketID) == "" {
		return nil, validationErrorf("custd: list bucket credentials needs environment and bucket IDs")
	}
	path := filesBucketPath(envID, bucketID) + "/credentials"
	return filesCallJSON[ListBucketCredentialsResponse](ctx, f.client, http.MethodGet, path, nil)
}

// IssueBucketCredential issues a new access key credential for a client bucket.
func (f *FilesClient) IssueBucketCredential(
	ctx context.Context, envID, bucketID string,
) (*IssuedBucketCredential, error) {
	if strings.TrimSpace(envID) == "" || strings.TrimSpace(bucketID) == "" {
		return nil, validationErrorf("custd: issue bucket credential needs environment and bucket IDs")
	}
	path := filesBucketPath(envID, bucketID) + "/credentials"
	return filesCallJSON[IssuedBucketCredential](ctx, f.client, http.MethodPost, path, nil)
}

// RevokeBucketCredential revokes an existing credential on a client bucket.
func (f *FilesClient) RevokeBucketCredential(ctx context.Context, envID, bucketID, credentialID string) error {
	if strings.TrimSpace(envID) == "" || strings.TrimSpace(bucketID) == "" || strings.TrimSpace(credentialID) == "" {
		return validationErrorf("custd: revoke bucket credential needs environment, bucket, and credential IDs")
	}
	path := filesBucketPath(envID, bucketID) + "/credentials/" + url.PathEscape(credentialID)
	_, _, err := f.client.exchangeChecked(ctx, "files request", &bufferedRequest{
		Method:  http.MethodDelete,
		URL:     strings.TrimRight(f.client.config.BaseURL, "/") + path,
		Headers: f.client.headers(false),
	})
	return err
}

func filesEnvBucketsPath(envID string) string {
	return filesAPIBasePath + "/environments/" + url.PathEscape(envID) + "/buckets"
}

func filesBucketPath(envID, bucketID string) string {
	return filesEnvBucketsPath(envID) + "/" + url.PathEscape(bucketID)
}
