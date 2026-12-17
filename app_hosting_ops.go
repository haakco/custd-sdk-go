package custd

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AppHostingLogHistoryOptions filters retained server log lines to one window and limit.
type AppHostingLogHistoryOptions struct {
	Start string
	End   string
	Limit int
}

// AppHostingLogHistory is retained server container output for one window.
type AppHostingLogHistory struct {
	Start           time.Time            `json:"start"`
	End             time.Time            `json:"end"`
	Detail          string               `json:"detail,omitempty"`
	Entries         []AppHostingLogEntry `json:"entries"`
	ExcludedEntries int                  `json:"excludedEntries"`
	Readable        bool                 `json:"readable"`
	Truncated       bool                 `json:"truncated"`
}

// AppHostingDatabaseRestoreRequest requests restoring the app's live database from a finished
// export. Confirm must be true.
type AppHostingDatabaseRestoreRequest struct {
	ExportID string `json:"exportId"`
	Confirm  bool   `json:"confirm"`
}

// AppHostingDatabaseRestore is one database restore operation's status and phase.
type AppHostingDatabaseRestore struct {
	RequestedAt  *time.Time `json:"requestedAt,omitempty"`
	CompletedAt  *time.Time `json:"completedAt,omitempty"`
	Failure      string     `json:"failure,omitempty"`
	ID           string     `json:"id"`
	Status       string     `json:"status"`
	Phase        string     `json:"phase"`
	IsOpen       bool       `json:"isOpen"`
	HoldsWriters bool       `json:"holdsWriters"`
}

// AppHostingScheduleJob is one declared scheduled job's current state.
type AppHostingScheduleJob struct {
	LastScheduledAt   string `json:"lastScheduledAt,omitempty"`
	LastSucceededAt   string `json:"lastSucceededAt,omitempty"`
	Key               string `json:"key"`
	Name              string `json:"name"`
	Schedule          string `json:"schedule"`
	Timezone          string `json:"timezone"`
	ConcurrencyPolicy string `json:"concurrencyPolicy"`
	ActiveRuns        int    `json:"activeRuns"`
	Suspended         bool   `json:"suspended"`
}

// AppHostingScheduleRun is one recent scheduled or manual job run.
type AppHostingScheduleRun struct {
	ScheduledAt     string `json:"scheduledAt,omitempty"`
	StartedAt       string `json:"startedAt,omitempty"`
	FinishedAt      string `json:"finishedAt,omitempty"`
	ObservedAt      string `json:"observedAt,omitempty"`
	ProcessKey      string `json:"processKey,omitempty"`
	Revision        string `json:"revision,omitempty"`
	Release         string `json:"release,omitempty"`
	Image           string `json:"image,omitempty"`
	RetryOf         string `json:"retryOf,omitempty"`
	Command         string `json:"command,omitempty"`
	Reason          string `json:"reason,omitempty"`
	Message         string `json:"message,omitempty"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	Status          string `json:"status"`
	DurationSeconds *int64 `json:"durationSeconds,omitempty"`
}

// AppHostingScheduleJobs lists each declared scheduled job and recent runs. Source is cluster or
// unavailable.
type AppHostingScheduleJobs struct {
	Source string                  `json:"source"`
	Detail string                  `json:"detail,omitempty"`
	Jobs   []AppHostingScheduleJob `json:"jobs"`
	Runs   []AppHostingScheduleRun `json:"runs"`
}

// AppHostingScheduleRunLog is one scheduled job run's container output.
type AppHostingScheduleRunLog struct {
	Source string `json:"source"`
	Output string `json:"output"`
	Detail string `json:"detail,omitempty"`
	Name   string `json:"name"`
}

// AppHostingScheduleRunAccepted is returned when an immediate schedule run is queued (202).
type AppHostingScheduleRunAccepted struct {
	ScheduleKey string `json:"scheduleKey"`
	RunToken    string `json:"runToken"`
	RunName     string `json:"runName"`
	Message     string `json:"message"`
}

// AppHostingBucketVersionQuery filters and paginates object versions in the environment's bucket.
type AppHostingBucketVersionQuery struct {
	Prefix          string
	KeyMarker       string
	VersionIDMarker string
	Limit           int
}

// AppHostingBucketObjectVersion is one version (or delete marker) of an object in the bucket.
type AppHostingBucketObjectVersion struct {
	LastModified   *time.Time `json:"lastModified,omitempty"`
	ETag           string     `json:"etag,omitempty"`
	Key            string     `json:"key"`
	VersionID      string     `json:"versionId"`
	Size           int64      `json:"size"`
	IsLatest       bool       `json:"isLatest"`
	IsDeleteMarker bool       `json:"isDeleteMarker"`
}

// AppHostingBucketObjectVersionPage is a page of object versions in the environment's bucket.
type AppHostingBucketObjectVersionPage struct {
	NextKeyMarker       string                          `json:"nextKeyMarker,omitempty"`
	NextVersionIDMarker string                          `json:"nextVersionIdMarker,omitempty"`
	Versions            []AppHostingBucketObjectVersion `json:"versions"`
	Truncated           bool                            `json:"truncated"`
}

// AppHostingBucketObjectRestoreRequest restores a prior version of a bucket object. Confirm must
// be true.
type AppHostingBucketObjectRestoreRequest struct {
	Key       string `json:"key"`
	VersionID string `json:"versionId"`
	Confirm   bool   `json:"confirm"`
}

// AppHostingBucketObjectRestore is the result of restoring a prior object version as the current
// object.
type AppHostingBucketObjectRestore struct {
	RestoredAt        *time.Time `json:"restoredAt,omitempty"`
	ETag              string     `json:"etag,omitempty"`
	Key               string     `json:"key"`
	SourceVersionID   string     `json:"sourceVersionId"`
	RestoredVersionID string     `json:"restoredVersionId,omitempty"`
}

// LogHistory reads retained container log lines for one window.
func (h *AppHostingClient) LogHistory(
	ctx context.Context, env AppHostingEnvironment, options AppHostingLogHistoryOptions,
) (*AppHostingLogHistory, error) {
	suffix := "/log-history"
	if query := encodeAppHostingLogHistoryQuery(options); query != "" {
		suffix += "?" + query
	}
	return appHostingRequest[AppHostingLogHistory](ctx, h, http.MethodGet, env, suffix, nil)
}

// RequestDatabaseRestore overwrites the app's live database from one finished export.
func (h *AppHostingClient) RequestDatabaseRestore(
	ctx context.Context, env AppHostingEnvironment, request AppHostingDatabaseRestoreRequest,
) (*AppHostingDatabaseRestore, error) {
	exportID := strings.TrimSpace(request.ExportID)
	if exportID == "" {
		return nil, validationErrorf("custd: app hosting database restore needs an export id")
	}
	payload := AppHostingDatabaseRestoreRequest{ExportID: exportID, Confirm: request.Confirm}
	return appHostingRequest[AppHostingDatabaseRestore](ctx, h, http.MethodPost, env, "/database-restores", payload)
}

// DatabaseRestore reads one database restore operation's status and phase.
func (h *AppHostingClient) DatabaseRestore(
	ctx context.Context, env AppHostingEnvironment, restoreID string,
) (*AppHostingDatabaseRestore, error) {
	restore := strings.TrimSpace(restoreID)
	if restore == "" {
		return nil, validationErrorf("custd: app hosting database restore needs a restore id")
	}
	return appHostingRequest[AppHostingDatabaseRestore](
		ctx, h, http.MethodGet, env, "/database-restores/"+url.PathEscape(restore), nil,
	)
}

// Schedules lists each declared scheduled job's current state and recent runs.
func (h *AppHostingClient) Schedules(
	ctx context.Context, env AppHostingEnvironment,
) (*AppHostingScheduleJobs, error) {
	return appHostingRequest[AppHostingScheduleJobs](ctx, h, http.MethodGet, env, "/schedules", nil)
}

// ScheduleRunLog reads one scheduled job run's container output on demand.
func (h *AppHostingClient) ScheduleRunLog(
	ctx context.Context, env AppHostingEnvironment, runName string,
) (*AppHostingScheduleRunLog, error) {
	run := strings.TrimSpace(runName)
	if run == "" {
		return nil, validationErrorf("custd: app hosting schedule run log needs a run name")
	}
	return appHostingRequest[AppHostingScheduleRunLog](
		ctx, h, http.MethodGet, env, "/schedules/runs/"+url.PathEscape(run)+"/log", nil,
	)
}

// PauseSchedule pauses future scheduled runs of one declared job.
func (h *AppHostingClient) PauseSchedule(
	ctx context.Context, env AppHostingEnvironment, key string,
) error {
	return h.appHostingScheduleAction(ctx, env, key, "/pause")
}

// ResumeSchedule resumes future scheduled runs of one paused declared job.
func (h *AppHostingClient) ResumeSchedule(
	ctx context.Context, env AppHostingEnvironment, key string,
) error {
	return h.appHostingScheduleAction(ctx, env, key, "/resume")
}

// RunScheduleNow queues an immediate run of one declared job.
func (h *AppHostingClient) RunScheduleNow(
	ctx context.Context, env AppHostingEnvironment, key string,
) (*AppHostingScheduleRunAccepted, error) {
	scheduleKey, err := appHostingScheduleKey(key)
	if err != nil {
		return nil, err
	}
	return appHostingRequest[AppHostingScheduleRunAccepted](
		ctx, h, http.MethodPost, env, "/schedules/"+url.PathEscape(scheduleKey)+"/run", nil,
	)
}

// BucketVersions lists object versions in the project environment's private bucket.
func (h *AppHostingClient) BucketVersions(
	ctx context.Context, env AppHostingEnvironment, query AppHostingBucketVersionQuery,
) (*AppHostingBucketObjectVersionPage, error) {
	if query.Limit < 0 {
		return nil, validationErrorf("custd: app hosting bucket version limit must be positive")
	}
	suffix := "/bucket/versions"
	if encoded := encodeAppHostingBucketVersionQuery(query); encoded != "" {
		suffix += "?" + encoded
	}
	return appHostingRequest[AppHostingBucketObjectVersionPage](ctx, h, http.MethodGet, env, suffix, nil)
}

// RestoreBucketObject restores a prior version of a bucket object as the current object.
func (h *AppHostingClient) RestoreBucketObject(
	ctx context.Context, env AppHostingEnvironment, request AppHostingBucketObjectRestoreRequest,
) (*AppHostingBucketObjectRestore, error) {
	key := strings.TrimSpace(request.Key)
	if key == "" {
		return nil, validationErrorf("custd: app hosting bucket object restore needs a key")
	}
	versionID := strings.TrimSpace(request.VersionID)
	if versionID == "" {
		return nil, validationErrorf("custd: app hosting bucket object restore needs a version id")
	}
	payload := AppHostingBucketObjectRestoreRequest{
		Key:       key,
		VersionID: versionID,
		Confirm:   request.Confirm,
	}
	return appHostingRequest[AppHostingBucketObjectRestore](ctx, h, http.MethodPost, env, "/bucket/restore", payload)
}

func (h *AppHostingClient) appHostingScheduleAction(
	ctx context.Context, env AppHostingEnvironment, key, action string,
) error {
	scheduleKey, err := appHostingScheduleKey(key)
	if err != nil {
		return err
	}
	path, err := appHostingPath(env)
	if err != nil {
		return err
	}
	_, err = appHostingSend(ctx, h, http.MethodPost, path+"/schedules/"+url.PathEscape(scheduleKey)+action, nil)
	return err
}

func appHostingScheduleKey(key string) (string, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "", validationErrorf("custd: app hosting schedule needs a key")
	}
	return trimmed, nil
}

func encodeAppHostingLogHistoryQuery(options AppHostingLogHistoryOptions) string {
	values := url.Values{}
	if start := strings.TrimSpace(options.Start); start != "" {
		values.Set("start", start)
	}
	if end := strings.TrimSpace(options.End); end != "" {
		values.Set("end", end)
	}
	if options.Limit > 0 {
		values.Set("limit", strconv.Itoa(options.Limit))
	}
	return values.Encode()
}

func encodeAppHostingBucketVersionQuery(query AppHostingBucketVersionQuery) string {
	values := url.Values{}
	if query.Prefix != "" {
		values.Set("prefix", query.Prefix)
	}
	if query.KeyMarker != "" {
		values.Set("keyMarker", query.KeyMarker)
	}
	if query.VersionIDMarker != "" {
		values.Set("versionIdMarker", query.VersionIDMarker)
	}
	if query.Limit > 0 {
		values.Set("limit", strconv.Itoa(query.Limit))
	}
	return values.Encode()
}
