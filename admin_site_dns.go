package custd

import (
	"context"
	"net/http"
	"time"
)

// AdminSiteDNSCheckState is where a domain's DNS check stands.
type AdminSiteDNSCheckState string

// The states of AdminSiteDNSCheck.State.
const (
	AdminSiteDNSCheckQueued    AdminSiteDNSCheckState = "queued"
	AdminSiteDNSCheckRunning   AdminSiteDNSCheckState = "running"
	AdminSiteDNSCheckCompleted AdminSiteDNSCheckState = "completed"
	AdminSiteDNSCheckFailed    AdminSiteDNSCheckState = "failed"
)

// AdminDNSPurpose is what a DNS lookup is for.
type AdminDNSPurpose string

// The values of AdminDNSLookup.Purpose.
const (
	AdminDNSPurposeDelegation AdminDNSPurpose = "delegation"
	AdminDNSPurposeWebsite    AdminDNSPurpose = "website"
	AdminDNSPurposeMail       AdminDNSPurpose = "mail"
	AdminDNSPurposeSPF        AdminDNSPurpose = "spf"
	AdminDNSPurposeDMARC      AdminDNSPurpose = "dmarc"
	AdminDNSPurposeDKIM       AdminDNSPurpose = "dkim"
	AdminDNSPurposeSafety     AdminDNSPurpose = "safety"
)

// AdminDNSRecordType is a DNS record type.
type AdminDNSRecordType string

// The record types a DNS check asks for or returns. CNAME is asked for only when declared as
// expected; SOA cannot be declared.
const (
	AdminDNSRecordTypeA      AdminDNSRecordType = "A"
	AdminDNSRecordTypeAAAA   AdminDNSRecordType = "AAAA"
	AdminDNSRecordTypeCNAME  AdminDNSRecordType = "CNAME"
	AdminDNSRecordTypeMX     AdminDNSRecordType = "MX"
	AdminDNSRecordTypeNS     AdminDNSRecordType = "NS"
	AdminDNSRecordTypeSOA    AdminDNSRecordType = "SOA"
	AdminDNSRecordTypeTXT    AdminDNSRecordType = "TXT"
	AdminDNSRecordTypeCAA    AdminDNSRecordType = "CAA"
	AdminDNSRecordTypeDS     AdminDNSRecordType = "DS"
	AdminDNSRecordTypeDNSKEY AdminDNSRecordType = "DNSKEY"
	AdminDNSRecordTypeRRSIG  AdminDNSRecordType = "RRSIG"
)

// AdminDNSOutcome is what a lookup established.
type AdminDNSOutcome string

// The values of AdminDNSLookup.Outcome.
const (
	AdminDNSOutcomeFound   AdminDNSOutcome = "found"
	AdminDNSOutcomeMissing AdminDNSOutcome = "missing"
	// AdminDNSOutcomeUnknown means no server gave an answer; never read it as missing.
	AdminDNSOutcomeUnknown AdminDNSOutcome = "unknown"
)

// AdminDNSAnswerStatus is how one server answered.
type AdminDNSAnswerStatus string

// The values of AdminDNSAnswer.Status.
const (
	AdminDNSAnswerStatusAnswer        AdminDNSAnswerStatus = "answer"
	AdminDNSAnswerStatusNoSuchName    AdminDNSAnswerStatus = "no_such_name"
	AdminDNSAnswerStatusNoRecords     AdminDNSAnswerStatus = "no_records"
	AdminDNSAnswerStatusServerFailure AdminDNSAnswerStatus = "server_failure"
	AdminDNSAnswerStatusTimeout       AdminDNSAnswerStatus = "timeout"
)

// AdminDNSMatch is how a declared record is compared with what is published.
type AdminDNSMatch string

// The values of AdminDNSExpectation.Match.
const (
	// AdminDNSMatchExact wants exactly the declared values and no others of that type.
	AdminDNSMatchExact AdminDNSMatch = "exact"
	// AdminDNSMatchSPF wants one SPF policy that lets every declared sender through.
	AdminDNSMatchSPF AdminDNSMatch = "spf"
	// AdminDNSMatchDMARC wants one valid DMARC policy that carries every declared tag.
	AdminDNSMatchDMARC AdminDNSMatch = "dmarc"
)

// AdminDNSExpectationResult is what the checks say about a declared record.
type AdminDNSExpectationResult string

// The values of AdminSiteDNSExpectation.Result.
const (
	AdminDNSExpectationPending   AdminDNSExpectationResult = "pending"
	AdminDNSExpectationMatched   AdminDNSExpectationResult = "matched"
	AdminDNSExpectationDifferent AdminDNSExpectationResult = "different"
	AdminDNSExpectationMissing   AdminDNSExpectationResult = "missing"
	// AdminDNSExpectationUnknown means no server gave an answer; never read it as missing.
	AdminDNSExpectationUnknown AdminDNSExpectationResult = "unknown"
)

// AdminDNSRecordKind is the kind of record a history period follows. SPF and DMARC are their TXT
// policies, followed apart from a name's other TXT records.
type AdminDNSRecordKind string

// The values of AdminDNSPeriod.RecordKind.
const (
	AdminDNSRecordKindA      AdminDNSRecordKind = "A"
	AdminDNSRecordKindAAAA   AdminDNSRecordKind = "AAAA"
	AdminDNSRecordKindCNAME  AdminDNSRecordKind = "CNAME"
	AdminDNSRecordKindMX     AdminDNSRecordKind = "MX"
	AdminDNSRecordKindNS     AdminDNSRecordKind = "NS"
	AdminDNSRecordKindTXT    AdminDNSRecordKind = "TXT"
	AdminDNSRecordKindSPF    AdminDNSRecordKind = "SPF"
	AdminDNSRecordKindDMARC  AdminDNSRecordKind = "DMARC"
	AdminDNSRecordKindCAA    AdminDNSRecordKind = "CAA"
	AdminDNSRecordKindDS     AdminDNSRecordKind = "DS"
	AdminDNSRecordKindDNSKEY AdminDNSRecordKind = "DNSKEY"
)

// AdminDNSAnswerState is how a record's servers answered during a period.
type AdminDNSAnswerState string

// The values of AdminDNSPeriod.State.
const (
	// AdminDNSAnswerStateSteady is every server giving the same answer.
	AdminDNSAnswerStateSteady AdminDNSAnswerState = "steady"
	// AdminDNSAnswerStateMixed is servers disagreeing; Contents is everything they gave.
	AdminDNSAnswerStateMixed AdminDNSAnswerState = "mixed"
	// AdminDNSAnswerStateRotating is an address changing inside one pool; Contents is the pool.
	AdminDNSAnswerStateRotating AdminDNSAnswerState = "rotating"
)

// AdminSiteDNSCheck is a domain's DNS check. Snapshot is the last completed reading, nil before
// the first; LastFailure says why the latest check failed.
type AdminSiteDNSCheck struct {
	DomainUUID  string                 `json:"domainUuid"`
	State       AdminSiteDNSCheckState `json:"state"`
	LastFailure string                 `json:"lastFailure,omitempty"`
	Snapshot    *AdminDNSSnapshot      `json:"snapshot,omitempty"`
}

// AdminDNSHealth summarizes delegation, DNSSEC, CAA, and nameserver safety observations.
type AdminDNSHealth struct {
	ParentNameservers   []string   `json:"parentNameservers,omitempty"`
	ZoneNameservers     []string   `json:"zoneNameservers,omitempty"`
	GlueMatched         *bool      `json:"glueMatched,omitempty"`
	AuthoritativeAll    *bool      `json:"authoritativeAll,omitempty"`
	SOAAgreed           *bool      `json:"soaAgreed,omitempty"`
	DistinctNetworks    int        `json:"distinctNetworks,omitempty"`
	OpenRecursion       []string   `json:"openRecursion,omitempty"`
	OpenAXFR            []string   `json:"openAxfr,omitempty"`
	DanglingCNAMEs      []string   `json:"danglingCnames,omitempty"`
	DNSSECSigned        bool       `json:"dnssecSigned,omitempty"`
	DSMatchesDNSKEY     *bool      `json:"dsMatchesDnskey,omitempty"`
	RRSIGEarliestExpiry *time.Time `json:"rrsigEarliestExpiry,omitempty"`
	DNSSECAlgorithms    []uint8    `json:"dnssecAlgorithms,omitempty"`
	CAAIssuers          []string   `json:"caaIssuers,omitempty"`
}

// AdminDNSSnapshot is every lookup of one completed check.
type AdminDNSSnapshot struct {
	CheckedAt time.Time        `json:"checkedAt"`
	Lookups   []AdminDNSLookup `json:"lookups"`
	Health    *AdminDNSHealth  `json:"health,omitempty"`
}

// AdminDNSLookup is one name and record type, with each server's own answer. Agreed is false when
// the servers that answered gave different records.
type AdminDNSLookup struct {
	Purpose    AdminDNSPurpose    `json:"purpose"`
	Host       string             `json:"host"`
	RecordType AdminDNSRecordType `json:"recordType"`
	Outcome    AdminDNSOutcome    `json:"outcome"`
	Records    []AdminDNSRecord   `json:"records"`
	Agreed     bool               `json:"agreed"`
	Answers    []AdminDNSAnswer   `json:"answers"`
}

// AdminDNSAnswer is what one DNS server, named by Source, returned.
type AdminDNSAnswer struct {
	Source        string               `json:"source"`
	Authoritative bool                 `json:"authoritative"`
	Status        AdminDNSAnswerStatus `json:"status"`
	Records       []AdminDNSRecord     `json:"records"`
}

// AdminDNSRecord is one DNS record.
type AdminDNSRecord struct {
	RecordType AdminDNSRecordType `json:"recordType"`
	Content    string             `json:"content"`
	TTLSeconds uint32             `json:"ttlSeconds"`
}

// AdminDNSExpectation is one record set the domain should publish. Host is the domain or a name
// beneath it. Values are record contents for exact, senders such as include:x or ip4:x for spf,
// and tags such as rua=mailto:x for dmarc, which alone may have none.
type AdminDNSExpectation struct {
	Host       string             `json:"host"`
	RecordType AdminDNSRecordType `json:"recordType"`
	Match      AdminDNSMatch      `json:"match"`
	Values     []string           `json:"values"`
}

// AdminSiteDNSExpectation is a declared record and its result. Observed and Since describe the
// last definite result, so a check no server answered does not lose them.
type AdminSiteDNSExpectation struct {
	AdminDNSExpectation
	Result    AdminDNSExpectationResult `json:"result"`
	Observed  []string                  `json:"observed"`
	Since     *time.Time                `json:"since,omitempty"`
	CheckedAt *time.Time                `json:"checkedAt,omitempty"`
}

// AdminSiteDNSExpectationsRequest replaces a domain's declared records.
type AdminSiteDNSExpectationsRequest struct {
	Expectations []AdminDNSExpectation `json:"expectations"`
}

// AdminSiteDNSExpectationList is a domain's declared records and their results.
type AdminSiteDNSExpectationList struct {
	Expectations []AdminSiteDNSExpectation `json:"expectations"`
}

// AdminDNSPeriod is a stretch of time during which one record's answer stayed the same.
type AdminDNSPeriod struct {
	Host       string             `json:"host"`
	RecordKind AdminDNSRecordKind `json:"recordKind"`
	// Contents is empty while there was no record.
	Contents []string            `json:"contents"`
	State    AdminDNSAnswerState `json:"state"`
	// FromStart marks the answer when watching began, which may be older than StartedAt.
	FromStart bool      `json:"fromStart"`
	StartedAt time.Time `json:"startedAt"`
	// ConfirmedAt is the last check that saw this answer.
	ConfirmedAt time.Time `json:"confirmedAt"`
	// EndedAt is nil while this is the current answer.
	EndedAt *time.Time `json:"endedAt,omitempty"`
}

// AdminSiteDNSHistory is a domain's record history, newest first.
type AdminSiteDNSHistory struct {
	Periods []AdminDNSPeriod `json:"periods"`
}

// DNSCheck returns the domain's DNS check state and its last completed reading.
func (c *SiteDomainAdminClient) DNSCheck(ctx context.Context, domainUUID string) (*AdminSiteDNSCheck, error) {
	var check AdminSiteDNSCheck
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/dns-check", nil, &check)
	return &check, err
}

// RequestDNSCheck queues a DNS check (202); read the result with DNSCheck.
func (c *SiteDomainAdminClient) RequestDNSCheck(ctx context.Context, domainUUID string) (*AdminSiteDNSCheck, error) {
	var check AdminSiteDNSCheck
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/dns-check", nil, &check)
	return &check, err
}

// DNSExpectations returns the records the domain should publish and whether each does.
func (c *SiteDomainAdminClient) DNSExpectations(ctx context.Context, domainUUID string) (*AdminSiteDNSExpectationList, error) {
	var list AdminSiteDNSExpectationList
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/dns-expectations", nil, &list)
	return &list, err
}

// SetDNSExpectations replaces the records the domain should publish. An empty list removes them all.
func (c *SiteDomainAdminClient) SetDNSExpectations(
	ctx context.Context, domainUUID string, request AdminSiteDNSExpectationsRequest,
) (*AdminSiteDNSExpectationList, error) {
	body := AdminSiteDNSExpectationsRequest{Expectations: make([]AdminDNSExpectation, len(request.Expectations))}
	for i, expectation := range request.Expectations {
		expectation.Values = nonNilSlice(expectation.Values)
		body.Expectations[i] = expectation
	}
	var list AdminSiteDNSExpectationList
	err := c.request(ctx, http.MethodPut, siteDomainPath(domainUUID)+"/dns-expectations", body, &list)
	return &list, err
}

// DNSHistory returns how the domain's records have changed, newest first.
func (c *SiteDomainAdminClient) DNSHistory(ctx context.Context, domainUUID string) (*AdminSiteDNSHistory, error) {
	var history AdminSiteDNSHistory
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/dns-history", nil, &history)
	return &history, err
}
