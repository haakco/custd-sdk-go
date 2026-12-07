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
)

// AdminDNSRecordType is a DNS record type.
type AdminDNSRecordType string

// The record types a DNS check asks for or returns. CNAME is only ever returned.
const (
	AdminDNSRecordTypeA     AdminDNSRecordType = "A"
	AdminDNSRecordTypeAAAA  AdminDNSRecordType = "AAAA"
	AdminDNSRecordTypeCNAME AdminDNSRecordType = "CNAME"
	AdminDNSRecordTypeMX    AdminDNSRecordType = "MX"
	AdminDNSRecordTypeNS    AdminDNSRecordType = "NS"
	AdminDNSRecordTypeSOA   AdminDNSRecordType = "SOA"
	AdminDNSRecordTypeTXT   AdminDNSRecordType = "TXT"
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

// AdminSiteDNSCheck is a domain's DNS check. Snapshot is the last completed reading, nil before
// the first; LastFailure says why the latest check failed.
type AdminSiteDNSCheck struct {
	DomainUUID  string                 `json:"domainUuid"`
	State       AdminSiteDNSCheckState `json:"state"`
	LastFailure string                 `json:"lastFailure,omitempty"`
	Snapshot    *AdminDNSSnapshot      `json:"snapshot,omitempty"`
}

// AdminDNSSnapshot is every lookup of one completed check.
type AdminDNSSnapshot struct {
	CheckedAt time.Time        `json:"checkedAt"`
	Lookups   []AdminDNSLookup `json:"lookups"`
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
