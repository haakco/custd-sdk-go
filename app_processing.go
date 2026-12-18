package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// AppProcessingMode controls which extraction tiers a job may use.
type AppProcessingMode string

const (
	AppProcessingModeDeterministic AppProcessingMode = "deterministic"
	AppProcessingModeAuto          AppProcessingMode = "auto"
	AppProcessingModeVision        AppProcessingMode = "vision"
)

// AppProcessingCreateJobRequest submits an organisation file for asynchronous processing.
type AppProcessingCreateJobRequest struct {
	FileID          string            `json:"fileId"`
	OrganisationID  string            `json:"organisationId"`
	Mode            AppProcessingMode `json:"mode,omitempty"`
	PipelineVersion string            `json:"pipelineVersion,omitempty"`
	PromptVersion   string            `json:"promptVersion,omitempty"`
	ModelKey        string            `json:"modelKey,omitempty"`
}

// AppProcessingJob describes one asynchronous processing job and its extracted outputs.
type AppProcessingJob struct {
	JobID                    string          `json:"jobId"`
	AppSlug                  string          `json:"appSlug"`
	Status                   string          `json:"status"`
	CompanyID                string          `json:"companyId"`
	ProjectID                string          `json:"projectId"`
	EnvironmentID            string          `json:"environmentId"`
	OrganisationID           string          `json:"organisationId"`
	FileID                   string          `json:"fileId"`
	VersionID                string          `json:"versionId,omitempty"`
	SHA256Hex                string          `json:"sha256Hex,omitempty"`
	DetectedContentType      string          `json:"detectedContentType,omitempty"`
	Mode                     string          `json:"mode"`
	PipelineVersion          string          `json:"pipelineVersion"`
	PromptVersion            string          `json:"promptVersion"`
	ModelKey                 string          `json:"modelKey,omitempty"`
	TierUsed                 string          `json:"tierUsed,omitempty"`
	AttemptCount             int             `json:"attemptCount"`
	InputTokens              int64           `json:"inputTokens"`
	OutputTokens             int64           `json:"outputTokens"`
	CostMicrosUSD            int64           `json:"costMicrosUsd"`
	BillingStatus            string          `json:"billingStatus"`
	Confidence               *float64        `json:"confidence,omitempty"`
	ExtractedText            string          `json:"extractedText,omitempty"`
	ExtractedMetadata        json.RawMessage `json:"extractedMetadata,omitempty"`
	ResultArtifactFileIDs    []string        `json:"resultArtifactFileIds"`
	EngineUsed               string          `json:"engineUsed,omitempty"`
	ModelUsed                string          `json:"modelUsed,omitempty"`
	FallbackReason           string          `json:"fallbackReason,omitempty"`
	ConfigSummary            json.RawMessage `json:"configSummary,omitempty"`
	ClassificationCategory   string          `json:"classificationCategory,omitempty"`
	ClassificationConfidence *float64        `json:"classificationConfidence,omitempty"`
	ClassificationStatus     string          `json:"classificationStatus,omitempty"`
	ClassificationReason     string          `json:"classificationReason,omitempty"`
	ErrorCode                string          `json:"errorCode,omitempty"`
	ErrorMessage             string          `json:"errorMessage,omitempty"`
	CreatedAt                time.Time       `json:"createdAt"`
	UpdatedAt                time.Time       `json:"updatedAt"`
	CompletedAt              *time.Time      `json:"completedAt,omitempty"`
}

// AppProcessingJobList holds jobs returned for an organisation.
type AppProcessingJobList struct {
	Jobs []AppProcessingJob `json:"jobs"`
}

// AppProcessingStatus reports app-processing readiness and worker count.
type AppProcessingStatus struct {
	Status      string `json:"status"`
	AppSlug     string `json:"appSlug"`
	WorkerCount int    `json:"workerCount"`
}

// AppProcessingMergeCandidatesRequest combines immutable extraction candidates with optional overrides.
type AppProcessingMergeCandidatesRequest struct {
	OrganisationID      string   `json:"organisationId"`
	SourceResultUUIDs   []string `json:"sourceResultUuids"`
	TextCandidateID     string   `json:"textCandidateId,omitempty"`
	DescriptionID       string   `json:"descriptionCandidateId,omitempty"`
	TextOverride        *string  `json:"textOverride,omitempty"`
	DescriptionOverride *string  `json:"descriptionOverride,omitempty"`
}

func appProcessingPath(slug string) string {
	return "/app-processing/" + url.PathEscape(slug)
}

// CreateAppProcessingJob submits a file for processing in the named organisation.
func (c *AuthProjectAdminClient) CreateAppProcessingJob(
	ctx context.Context, slug string, request AppProcessingCreateJobRequest,
) (*AppProcessingJob, error) {
	var out AppProcessingJob
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, appProcessingPath(slug)+"/jobs", request, &out)
	return &out, err
}

// ListAppProcessingJobs lists recent processing jobs for one organisation.
func (c *AuthProjectAdminClient) ListAppProcessingJobs(
	ctx context.Context, slug, organisationID string,
) (*AppProcessingJobList, error) {
	var out AppProcessingJobList
	q := url.Values{"organisationId": {organisationID}}
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, appProcessingPath(slug)+"/jobs?"+q.Encode(), nil, &out)
	return &out, err
}

// GetAppProcessingJob fetches one processing job by UUID for an organisation.
func (c *AuthProjectAdminClient) GetAppProcessingJob(
	ctx context.Context, slug, jobID, organisationID string,
) (*AppProcessingJob, error) {
	var out AppProcessingJob
	q := url.Values{"organisationId": {organisationID}}
	path := appProcessingPath(slug) + "/jobs/" + url.PathEscape(jobID) + "?" + q.Encode()
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// GetAppProcessingStatus reports processing-api readiness for the app.
func (c *AuthProjectAdminClient) GetAppProcessingStatus(
	ctx context.Context, slug string,
) (*AppProcessingStatus, error) {
	var out AppProcessingStatus
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, appProcessingPath(slug)+"/status", nil, &out)
	return &out, err
}

// AppProcessingDocumentCategory defines one document classification category.
type AppProcessingDocumentCategory struct {
	Slug        string `json:"slug"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// AppProcessingConfig describes an app's vision opt-in, provider/model preference, cap, and categories.
type AppProcessingConfig struct {
	AppSlug                    string                          `json:"appSlug"`
	VisionOptedIn              bool                            `json:"visionOptedIn"`
	PreferredProvider          string                          `json:"preferredProvider,omitempty"`
	PreferredModel             string                          `json:"preferredModel,omitempty"`
	MonthlyCapMicrosUSD        int64                           `json:"monthlyCapMicrosUsd"`
	PlatformMaxCapMicrosUSD    int64                           `json:"platformMaxCapMicrosUsd"`
	Categories                 []AppProcessingDocumentCategory `json:"categories"`
	CurrentMonthSpendMicrosUSD int64                           `json:"currentMonthSpendMicrosUsd"`
}

// AppProcessingUpdateConfigRequest updates an app's processing configuration.
type AppProcessingUpdateConfigRequest struct {
	VisionOptedIn       bool                            `json:"visionOptedIn"`
	PreferredProvider   string                          `json:"preferredProvider,omitempty"`
	PreferredModel      string                          `json:"preferredModel,omitempty"`
	MonthlyCapMicrosUSD int64                           `json:"monthlyCapMicrosUsd"`
	Categories          []AppProcessingDocumentCategory `json:"categories"`
}

// AppProcessingUsage reports monthly processing spend, caps, and job counts.
type AppProcessingUsage struct {
	MonthKey                string `json:"monthKey"`
	SpendMicrosUSD          int64  `json:"spendMicrosUsd"`
	CapMicrosUSD            int64  `json:"capMicrosUsd"`
	PlatformMaxCapMicrosUSD int64  `json:"platformMaxCapMicrosUsd"`
	FallbackJobsCount       int64  `json:"fallbackJobsCount"`
	VisionJobsCount         int64  `json:"visionJobsCount"`
}

// AppProcessingListJobsOptions holds optional filters and pagination for listing processing jobs.
type AppProcessingListJobsOptions struct {
	OrganisationID string
	Limit          int64
	Offset         int64
}

// AppProcessingUsageOptions holds optional query filters for reading monthly processing usage.
type AppProcessingUsageOptions struct {
	Month          string
	OrganisationID string
}

// ListAppProcessingJobsPage lists processing jobs with optional organisation, limit, and offset parameters.
func (c *AuthProjectAdminClient) ListAppProcessingJobsPage(
	ctx context.Context, slug string, opts AppProcessingListJobsOptions,
) (*AppProcessingJobList, error) {
	q := url.Values{}
	if opts.OrganisationID != "" {
		q.Set("organisationId", opts.OrganisationID)
	}
	if opts.Limit > 0 {
		q.Set("limit", strconv.FormatInt(opts.Limit, 10))
	}
	if opts.Offset > 0 {
		q.Set("offset", strconv.FormatInt(opts.Offset, 10))
	}
	path := appProcessingPath(slug) + "/jobs"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out AppProcessingJobList
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}

// MergeAppProcessingCandidates records a merged candidate provenance result for split selection.
func (c *AuthProjectAdminClient) MergeAppProcessingCandidates(
	ctx context.Context, slug string, request AppProcessingMergeCandidatesRequest,
) (*AppProcessingJob, error) {
	var out AppProcessingJob
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, appProcessingPath(slug)+"/candidates/merge", request, &out)
	return &out, err
}

// GetAppProcessingConfig fetches an app's processing configuration and current month spend.
func (c *AuthProjectAdminClient) GetAppProcessingConfig(
	ctx context.Context, slug string,
) (*AppProcessingConfig, error) {
	var out AppProcessingConfig
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, appProcessingPath(slug)+"/config", nil, &out)
	return &out, err
}

// UpdateAppProcessingConfig replaces an app's processing configuration.
func (c *AuthProjectAdminClient) UpdateAppProcessingConfig(
	ctx context.Context, slug string, request AppProcessingUpdateConfigRequest,
) (*AppProcessingConfig, error) {
	var out AppProcessingConfig
	err := c.admin.requestNonAdmin(ctx, http.MethodPut, appProcessingPath(slug)+"/config", request, &out)
	return &out, err
}

// GetAppProcessingUsage reads monthly processing spend and job counts for an app.
func (c *AuthProjectAdminClient) GetAppProcessingUsage(
	ctx context.Context, slug string, opts ...AppProcessingUsageOptions,
) (*AppProcessingUsage, error) {
	q := url.Values{}
	if len(opts) > 0 {
		if opts[0].Month != "" {
			q.Set("month", opts[0].Month)
		}
		if opts[0].OrganisationID != "" {
			q.Set("organisationId", opts[0].OrganisationID)
		}
	}
	path := appProcessingPath(slug) + "/usage"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out AppProcessingUsage
	err := c.admin.requestNonAdmin(ctx, http.MethodGet, path, nil, &out)
	return &out, err
}
