package custd

import (
	"context"
	"net/http"
	"time"
)

// AdminMailCheckKind is one thing checked about a mail server or sending address.
type AdminMailCheckKind string

// The values of AdminMailCheck.Kind.
const (
	// AdminMailCheckAddress is a mail server's name having an address of its own, not an alias.
	AdminMailCheckAddress AdminMailCheckKind = "address"
	// AdminMailCheckEncryption is a mail server offering encryption with a certificate for its name.
	AdminMailCheckEncryption AdminMailCheckKind = "encryption"
	// AdminMailCheckReverseDNS is a sending address's reverse DNS giving its name.
	AdminMailCheckReverseDNS AdminMailCheckKind = "reverse-dns"
	// AdminMailCheckForwardDNS is the name giving the sending address back.
	AdminMailCheckForwardDNS AdminMailCheckKind = "forward-dns"
	// AdminMailCheckBlocklistNordSpam is the sending address not being on NordSpam.
	AdminMailCheckBlocklistNordSpam AdminMailCheckKind = "blocklist-nordspam"
	// AdminMailCheckBlocklistPSBL is the sending address not being on PSBL.
	AdminMailCheckBlocklistPSBL AdminMailCheckKind = "blocklist-psbl"
)

// AdminMailCheckResult is what a mail check concluded.
type AdminMailCheckResult string

// The values of AdminMailCheck.Result. LastResult is never unknown.
const (
	AdminMailCheckPassed AdminMailCheckResult = "passed"
	AdminMailCheckFailed AdminMailCheckResult = "failed"
	// AdminMailCheckUnknown means nothing definite was learned; never read it as failed.
	AdminMailCheckUnknown AdminMailCheckResult = "unknown"
)

// AdminMailSender is a public IP address that sends mail for the domain, and the host name its
// reverse DNS should give.
type AdminMailSender struct {
	Address string `json:"address"`
	Name    string `json:"name"`
}

// AdminSiteMailSendersRequest replaces the addresses a domain sends mail from.
type AdminSiteMailSendersRequest struct {
	Senders []AdminMailSender `json:"senders"`
}

// AdminSiteMailCheck is a domain's sending addresses and its mail check. Snapshot is the last
// completed check, nil before the first.
type AdminSiteMailCheck struct {
	DomainUUID string                 `json:"domainUuid"`
	State      AdminSiteDNSCheckState `json:"state"`
	Senders    []AdminMailSender      `json:"senders"`
	Snapshot   *AdminMailSnapshot     `json:"snapshot,omitempty"`
}

// AdminMailSnapshot is every mail server and sending address checked together.
type AdminMailSnapshot struct {
	CheckedAt time.Time          `json:"checkedAt"`
	Subjects  []AdminMailSubject `json:"subjects"`
}

// AdminMailSubject is a mail server the domain's MX records name, or an address it sends from.
// Address is empty for a mail server.
type AdminMailSubject struct {
	Host    string           `json:"host"`
	Address string           `json:"address,omitempty"`
	Checks  []AdminMailCheck `json:"checks"`
}

// AdminMailCheck is one check's result. Detail is what was found, for a person to read. LastResult
// and Since are its last definite result and when that began, empty before the first.
type AdminMailCheck struct {
	Kind       AdminMailCheckKind   `json:"kind"`
	Result     AdminMailCheckResult `json:"result"`
	Detail     string               `json:"detail"`
	LastResult AdminMailCheckResult `json:"lastResult,omitempty"`
	Since      *time.Time           `json:"since,omitempty"`
}

// MailCheck returns the domain's sending addresses and the latest check of them and its mail servers.
func (c *SiteDomainAdminClient) MailCheck(ctx context.Context, domainUUID string) (*AdminSiteMailCheck, error) {
	var check AdminSiteMailCheck
	err := c.request(ctx, http.MethodGet, siteDomainPath(domainUUID)+"/mail-check", nil, &check)
	return &check, err
}

// RequestMailCheck queues a mail check (202); read the result with MailCheck. No mail is sent.
func (c *SiteDomainAdminClient) RequestMailCheck(ctx context.Context, domainUUID string) (*AdminSiteMailCheck, error) {
	var check AdminSiteMailCheck
	err := c.request(ctx, http.MethodPost, siteDomainPath(domainUUID)+"/mail-check", nil, &check)
	return &check, err
}

// SetMailSenders replaces the addresses the domain sends mail from and queues a check. An empty
// list removes them all.
func (c *SiteDomainAdminClient) SetMailSenders(
	ctx context.Context, domainUUID string, request AdminSiteMailSendersRequest,
) (*AdminSiteMailCheck, error) {
	request.Senders = nonNilSlice(request.Senders)
	var check AdminSiteMailCheck
	err := c.request(ctx, http.MethodPut, siteDomainPath(domainUUID)+"/mail-senders", request, &check)
	return &check, err
}
