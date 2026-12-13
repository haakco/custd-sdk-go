package custd

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// A hosted environment's downloadable client releases: one immutable published version of
// the app's desktop or CLI program, files per OS and architecture with sha256 and size.
// A release is created from its manifest, each file is uploaded as raw bytes, the release
// is verified once every file reads back intact, and withdrawing a bad version makes the
// newest verified one latest again. The app signs its own files; Custd never holds a key.

// ClientReleaseState is a client release's lifecycle state.
type ClientReleaseState string

const (
	// ClientReleaseStatePending accepts uploads until every file reads back intact.
	ClientReleaseStatePending ClientReleaseState = "pending"
	// ClientReleaseStateVerified is offered for download.
	ClientReleaseStateVerified ClientReleaseState = "verified"
	// ClientReleaseStateWithdrawn is never offered or downloadable again.
	ClientReleaseStateWithdrawn ClientReleaseState = "withdrawn"
)

// ClientReleaseFile is one downloadable artifact of a client release.
type ClientReleaseFile struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// ClientReleaseManifest is the whole stored contract of one client release.
type ClientReleaseManifest struct {
	Schema         int                 `json:"schema"`
	ReleaseID      string              `json:"releaseId"`
	ReleaseVersion string              `json:"releaseVersion"`
	MinimumVersion string              `json:"minimumVersion,omitempty"`
	CreatedAt      time.Time           `json:"createdAt"`
	Files          []ClientReleaseFile `json:"files"`
}

// ClientRelease is one stored client release with its manifest.
type ClientRelease struct {
	ReleaseID      string                `json:"releaseId"`
	Version        string                `json:"version"`
	MinimumVersion string                `json:"minimumVersion,omitempty"`
	State          ClientReleaseState    `json:"state"`
	FileCount      int                   `json:"fileCount"`
	TotalBytes     int64                 `json:"totalBytes"`
	CreatedAt      time.Time             `json:"createdAt"`
	VerifiedAt     *time.Time            `json:"verifiedAt,omitempty"`
	WithdrawnAt    *time.Time            `json:"withdrawnAt,omitempty"`
	Manifest       ClientReleaseManifest `json:"manifest"`
}

// ClientReleaseSummary is one client release in a list, without its file manifest.
type ClientReleaseSummary struct {
	ReleaseID      string             `json:"releaseId"`
	Version        string             `json:"version"`
	MinimumVersion string             `json:"minimumVersion,omitempty"`
	State          ClientReleaseState `json:"state"`
	FileCount      int                `json:"fileCount"`
	TotalBytes     int64              `json:"totalBytes"`
	CreatedAt      time.Time          `json:"createdAt"`
	VerifiedAt     *time.Time         `json:"verifiedAt,omitempty"`
	WithdrawnAt    *time.Time         `json:"withdrawnAt,omitempty"`
}

// ClientReleaseList is an environment's most recent client releases, newest first.
type ClientReleaseList struct {
	Releases []ClientReleaseSummary `json:"releases"`
}

// CreateClientReleaseRequest is a new client release: its version and files. The server
// assigns the release identifier and creation time. Repeating a version with the same
// files returns the existing release; different files under one version are refused.
type CreateClientReleaseRequest struct {
	Version        string              `json:"version"`
	MinimumVersion string              `json:"minimumVersion,omitempty"`
	Files          []ClientReleaseFile `json:"files"`
}

// ClientReleaseUploadedFile is the receipt for one stored client-release file.
type ClientReleaseUploadedFile struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// CreateClientRelease records a new, unverified client release from its manifest.
func (c *AuthProjectAdminClient) CreateClientRelease(
	ctx context.Context, projectID, environmentID string, req CreateClientReleaseRequest, options AuthProjectRequestOptions,
) (*ClientRelease, error) {
	var out ClientRelease
	if err := c.admin.requestWithHeaders(
		ctx, http.MethodPost, clientReleasesPath(projectID, environmentID), req, &out, authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListClientReleases reads the environment's most recent client releases, newest first.
func (c *AuthProjectAdminClient) ListClientReleases(
	ctx context.Context, projectID, environmentID string, limit int, options AuthProjectRequestOptions,
) (*ClientReleaseList, error) {
	path := clientReleasesPath(projectID, environmentID)
	if limit > 0 {
		path += "?limit=" + strconv.Itoa(limit)
	}
	var out ClientReleaseList
	if err := c.admin.requestWithHeaders(ctx, http.MethodGet, path, nil, &out, authProjectHeaders(options)); err != nil {
		return nil, err
	}
	return &out, nil
}

// UploadClientReleaseFile stores one manifest file of a pending client release. The bytes
// are checked against the manifest's size and sha256 before anything is written.
func (c *AuthProjectAdminClient) UploadClientReleaseFile(
	ctx context.Context, projectID, environmentID, releaseID, osName, arch, name string, data []byte,
	options AuthProjectRequestOptions,
) (*ClientReleaseUploadedFile, error) {
	var out ClientReleaseUploadedFile
	path := clientReleasePath(projectID, environmentID, releaseID) + "/files/" +
		url.PathEscape(osName) + "/" + url.PathEscape(arch) + "/" + url.PathEscape(name)
	if _, err := sendAuthProjectRawRequest(
		ctx, c.admin, http.MethodPost, path, data, "application/octet-stream", &out, authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}

// VerifyClientRelease reads every file back and marks the release verified when all match.
func (c *AuthProjectAdminClient) VerifyClientRelease(
	ctx context.Context, projectID, environmentID, releaseID string, options AuthProjectRequestOptions,
) (*ClientRelease, error) {
	var out ClientRelease
	if err := c.admin.requestWithHeaders(
		ctx, http.MethodPost, clientReleasePath(projectID, environmentID, releaseID)+"/verify", nil, &out,
		authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}

// WithdrawClientRelease marks a release withdrawn so it is no longer offered or
// downloadable: latest falls back to the newest verified, not-withdrawn release.
func (c *AuthProjectAdminClient) WithdrawClientRelease(
	ctx context.Context, projectID, environmentID, releaseID string, options AuthProjectRequestOptions,
) (*ClientRelease, error) {
	var out ClientRelease
	if err := c.admin.requestWithHeaders(
		ctx, http.MethodPost, clientReleasePath(projectID, environmentID, releaseID)+"/withdraw", nil, &out,
		authProjectHeaders(options),
	); err != nil {
		return nil, err
	}
	return &out, nil
}

func clientReleasesPath(projectID, environmentID string) string {
	return authProjectEnvironmentPath(projectID, environmentID) + "/client-releases"
}

func clientReleasePath(projectID, environmentID, releaseID string) string {
	return clientReleasesPath(projectID, environmentID) + "/" + url.PathEscape(releaseID)
}
