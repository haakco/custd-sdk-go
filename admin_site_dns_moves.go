package custd

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// AdminSiteRegistrationPeriod is a change-only stretch of time during which RDAP metadata stayed identical.
type AdminSiteRegistrationPeriod struct {
	Domain      string     `json:"domain"`
	Source      string     `json:"source,omitempty"`
	Registrar   string     `json:"registrar,omitempty"`
	CreatedAt   *time.Time `json:"createdAt,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	Statuses    []string   `json:"statuses"`
	Nameservers []string   `json:"nameservers"`
	FromStart   bool       `json:"fromStart"`
	StartedAt   time.Time  `json:"startedAt"`
	ConfirmedAt time.Time  `json:"confirmedAt"`
	EndedAt     *time.Time `json:"endedAt,omitempty"`
}

// AdminSiteRegistrationHistory is a domain's registration metadata history, newest first.
type AdminSiteRegistrationHistory struct {
	Periods []AdminSiteRegistrationPeriod `json:"periods"`
}

// AdminDomainMoveDirection describes what kind of DNS change a move tracks.
type AdminDomainMoveDirection string

// The values of AdminDomainMove.Direction.
const (
	AdminMoveDirectionIn         AdminDomainMoveDirection = "move_in"
	AdminMoveDirectionOut        AdminDomainMoveDirection = "move_out"
	AdminMoveDirectionNameserver AdminDomainMoveDirection = "nameserver_change"
)

// AdminDomainMoveState is the lifecycle state of one tracked domain move.
type AdminDomainMoveState string

// The values of AdminDomainMove.State.
const (
	AdminMoveStateActive    AdminDomainMoveState = "active"
	AdminMoveStateCompleted AdminDomainMoveState = "completed"
	AdminMoveStateExpired   AdminDomainMoveState = "expired"
	AdminMoveStateCancelled AdminDomainMoveState = "cancelled"
)

// AdminDomainMoveStep records one propagation milestone with completion time and optional TTL countdown.
type AdminDomainMoveStep struct {
	Key                 string     `json:"key"`
	Label               string     `json:"label"`
	Done                bool       `json:"done"`
	CompletedAt         *time.Time `json:"completedAt,omitempty"`
	TTLRemainingSeconds uint32     `json:"ttlRemainingSeconds,omitempty"`
	Detail              string     `json:"detail,omitempty"`
}

// AdminDomainMoveWarning flags a risk observed before or during a domain move.
type AdminDomainMoveWarning struct {
	Code     string    `json:"code"`
	Message  string    `json:"message"`
	Detected time.Time `json:"detectedAt"`
}

// AdminDomainMoveDiffRecord summarizes one record change between the before and after snapshots.
type AdminDomainMoveDiffRecord struct {
	Host       string             `json:"host"`
	RecordType AdminDNSRecordType `json:"recordType"`
	Before     []string           `json:"before"`
	After      []string           `json:"after"`
}

// AdminDomainMove is one active or finished domain migration workflow.
type AdminDomainMove struct {
	UUID               string                      `json:"uuid"`
	DomainUUID         string                      `json:"domainUuid"`
	Direction          AdminDomainMoveDirection    `json:"direction"`
	State              AdminDomainMoveState        `json:"state"`
	ExpectedRecords    []AdminDNSExpectation       `json:"expectedRecords"`
	BeforeSnapshot     *AdminDNSSnapshot           `json:"beforeSnapshot,omitempty"`
	AfterSnapshot      *AdminDNSSnapshot           `json:"afterSnapshot,omitempty"`
	Steps              []AdminDomainMoveStep       `json:"steps"`
	Warnings           []AdminDomainMoveWarning    `json:"warnings"`
	Diff               []AdminDomainMoveDiffRecord `json:"diff,omitempty"`
	ConsecutiveMatches int                         `json:"consecutiveMatches"`
	RequiredMatches    int                         `json:"requiredMatches"`
	StartedAt          time.Time                   `json:"startedAt"`
	ExpiresAt          time.Time                   `json:"expiresAt"`
	CompletedAt        *time.Time                  `json:"completedAt,omitempty"`
	LastCheckedAt      *time.Time                  `json:"lastCheckedAt,omitempty"`
}

// AdminDomainMoveList holds a domain's moves, newest first.
type AdminDomainMoveList struct {
	Moves []AdminDomainMove `json:"moves"`
}

// AdminStartDomainMoveRequest starts tracking a domain move.
type AdminStartDomainMoveRequest struct {
	Direction       AdminDomainMoveDirection `json:"direction"`
	ExpectedRecords []AdminDNSExpectation    `json:"expectedRecords"`
	DurationHours   int                      `json:"durationHours,omitempty"`
	RequiredMatches int                      `json:"requiredMatches,omitempty"`
}

// AdminExtendDomainMoveRequest extends an active move's expiry window.
type AdminExtendDomainMoveRequest struct {
	AddHours int `json:"addHours"`
}

// RegistrationHistory returns change-only RDAP registration readings for a domain, newest first.
func (c *SiteDomainAdminClient) RegistrationHistory(
	ctx context.Context, domainUUID string,
) (*AdminSiteRegistrationHistory, error) {
	var history AdminSiteRegistrationHistory
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/registration-history", nil, &history)
	return &history, err
}

// DomainMoves lists a domain's move workflows, newest first.
func (c *SiteDomainAdminClient) DomainMoves(ctx context.Context, domainUUID string) (*AdminDomainMoveList, error) {
	var list AdminDomainMoveList
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/moves", nil, &list)
	return &list, err
}

// DomainMove returns one move workflow by UUID.
func (c *SiteDomainAdminClient) DomainMove(ctx context.Context, domainUUID, moveUUID string) (*AdminDomainMove, error) {
	var move AdminDomainMove
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/moves/"+url.PathEscape(moveUUID), nil, &move)
	return &move, err
}

// StartDomainMove starts tracking a move-in, move-out, or nameserver change.
func (c *SiteDomainAdminClient) StartDomainMove(
	ctx context.Context, domainUUID string, req AdminStartDomainMoveRequest,
) (*AdminDomainMove, error) {
	body := req
	body.ExpectedRecords = make([]AdminDNSExpectation, len(req.ExpectedRecords))
	for i, exp := range req.ExpectedRecords {
		exp.Values = nonNilSlice(exp.Values)
		body.ExpectedRecords[i] = exp
	}
	var move AdminDomainMove
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/moves", body, &move)
	return &move, err
}

// ExtendDomainMove adds hours to an active move's expiry window.
func (c *SiteDomainAdminClient) ExtendDomainMove(
	ctx context.Context, domainUUID, moveUUID string, req AdminExtendDomainMoveRequest,
) (*AdminDomainMove, error) {
	var move AdminDomainMove
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/moves/"+url.PathEscape(moveUUID)+"/extend", req, &move)
	return &move, err
}

// CancelDomainMove marks an active move cancelled.
func (c *SiteDomainAdminClient) CancelDomainMove(
	ctx context.Context, domainUUID, moveUUID string,
) (*AdminDomainMove, error) {
	var move AdminDomainMove
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/moves/"+url.PathEscape(moveUUID)+"/cancel", nil, &move)
	return &move, err
}
