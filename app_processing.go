package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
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
	JobID                 string          `json:"jobId"`
	AppSlug               string          `json:"appSlug"`
	Status                string          `json:"status"`
	CompanyID             string          `json:"companyId"`
	ProjectID             string          `json:"projectId"`
	EnvironmentID         string          `json:"environmentId"`
	OrganisationID        string          `json:"organisationId"`
	FileID                string          `json:"fileId"`
	VersionID             string          `json:"versionId,omitempty"`
	SHA256Hex             string          `json:"sha256Hex,omitempty"`
	DetectedContentType   string          `json:"detectedContentType,omitempty"`
	Mode                  string          `json:"mode"`
	PipelineVersion       string          `json:"pipelineVersion"`
	PromptVersion         string          `json:"promptVersion"`
	ModelKey              string          `json:"modelKey,omitempty"`
	TierUsed              string          `json:"tierUsed,omitempty"`
	AttemptCount          int             `json:"attemptCount"`
	InputTokens           int64           `json:"inputTokens"`
	OutputTokens          int64           `json:"outputTokens"`
	CostMicrosUSD         int64           `json:"costMicrosUsd"`
	BillingStatus         string          `json:"billingStatus"`
	Confidence            *float64        `json:"confidence,omitempty"`
	ExtractedText         string          `json:"extractedText,omitempty"`
	ExtractedMetadata     json.RawMessage `json:"extractedMetadata,omitempty"`
	ResultArtifactFileIDs []string        `json:"resultArtifactFileIds"`
	ErrorCode             string          `json:"errorCode,omitempty"`
	ErrorMessage          string          `json:"errorMessage,omitempty"`
	CreatedAt             time.Time       `json:"createdAt"`
	UpdatedAt             time.Time       `json:"updatedAt"`
	CompletedAt           *time.Time      `json:"completedAt,omitempty"`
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

// MergeAppProcessingCandidates records a merged candidate provenance result for split selection.
func (c *AuthProjectAdminClient) MergeAppProcessingCandidates(
	ctx context.Context, slug string, request AppProcessingMergeCandidatesRequest,
) (*AppProcessingJob, error) {
	var out AppProcessingJob
	err := c.admin.requestNonAdmin(ctx, http.MethodPost, appProcessingPath(slug)+"/candidates/merge", request, &out)
	return &out, err
}
