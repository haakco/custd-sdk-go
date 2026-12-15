package custd

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// AppHostingDomainState is how far one of the app's own domains has got.
type AppHostingDomainState string

// Domain states.
const (
	// AppHostingDomainProofNeeded waits for the company domain's ownership record.
	AppHostingDomainProofNeeded AppHostingDomainState = "proof_needed"
	// AppHostingDomainDNSPending waits for DNS to point at the app.
	AppHostingDomainDNSPending AppHostingDomainState = "dns_pending"
	// AppHostingDomainHTTPSPending waits for the certificate.
	AppHostingDomainHTTPSPending AppHostingDomainState = "https_pending"
	AppHostingDomainReady        AppHostingDomainState = "ready"
	AppHostingDomainRemoving     AppHostingDomainState = "removing"
)

// AppHostingDomainTarget is the half of the app a domain serves.
type AppHostingDomainTarget string

// Domain targets.
const (
	AppHostingDomainPages  AppHostingDomainTarget = "pages"
	AppHostingDomainServer AppHostingDomainTarget = "server"
)

// AppHostingDomainRequest names the domain to add and whether it serves the app's pages or its server.
type AppHostingDomainRequest struct {
	Hostname string                 `json:"hostname"`
	Target   AppHostingDomainTarget `json:"target" jsonschema:"pages or server."`
}

// AppHostingDomainRecord is one DNS record to add. Purpose is ownership or routing.
type AppHostingDomainRecord struct {
	Purpose string `json:"purpose"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Value   string `json:"value"`
}

// AppHostingDomain is one of the app's own domains, with the DNS records to add now.
// CompanyDomain is the company domain that covers the name, or the one to prove first. In
// proof_needed, Records carries that company domain's TXT record, which proves every name under
// it; Records is empty when the record is not known until the next check.
type AppHostingDomain struct {
	ID            string                   `json:"id"`
	Hostname      string                   `json:"hostname"`
	Target        AppHostingDomainTarget   `json:"target"`
	State         AppHostingDomainState    `json:"state"`
	Records       []AppHostingDomainRecord `json:"records"`
	Main          bool                     `json:"main"`
	CompanyDomain string                   `json:"companyDomain,omitempty"`
}

// AppHostingDomainList is the app's own domains, oldest first.
type AppHostingDomainList struct {
	Domains []AppHostingDomain `json:"domains"`
}

// Domains lists the app's own domains.
func (h *AppHostingClient) Domains(ctx context.Context, env AppHostingEnvironment) (*AppHostingDomainList, error) {
	return appHostingRequest[AppHostingDomainList](ctx, h, http.MethodGet, env, "/domains", nil)
}

// AddDomain adds a domain. A name a proven company domain covers goes straight on to its routing
// records; otherwise it returns the company domain's TXT record, which proves every name under it.
func (h *AppHostingClient) AddDomain(ctx context.Context, env AppHostingEnvironment, request AppHostingDomainRequest) (*AppHostingDomain, error) {
	return appHostingRequest[AppHostingDomain](ctx, h, http.MethodPost, env, "/domains", request)
}

// CheckDomain checks a domain's DNS. Call it after each DNS change.
func (h *AppHostingClient) CheckDomain(ctx context.Context, env AppHostingEnvironment, domainID string) (*AppHostingDomain, error) {
	suffix, err := appHostingDomainSuffix(domainID)
	if err != nil {
		return nil, err
	}
	return appHostingRequest[AppHostingDomain](ctx, h, http.MethodPost, env, suffix+"/check", nil)
}

// MakeDomainMain makes a ready domain the server's main address.
func (h *AppHostingClient) MakeDomainMain(ctx context.Context, env AppHostingEnvironment, domainID string) (*AppHostingDomain, error) {
	suffix, err := appHostingDomainSuffix(domainID)
	if err != nil {
		return nil, err
	}
	return appHostingRequest[AppHostingDomain](ctx, h, http.MethodPost, env, suffix+"/main", nil)
}

// RemoveDomain stops sign-in on the domain at once and starts removing it.
func (h *AppHostingClient) RemoveDomain(ctx context.Context, env AppHostingEnvironment, domainID string) error {
	suffix, err := appHostingDomainSuffix(domainID)
	if err != nil {
		return err
	}
	path, err := appHostingPath(env)
	if err != nil {
		return err
	}
	_, err = appHostingSend(ctx, h, http.MethodDelete, path+suffix, nil)
	return err
}

func appHostingDomainSuffix(domainID string) (string, error) {
	domain := strings.TrimSpace(domainID)
	if domain == "" {
		return "", validationErrorf("custd: app hosting domain needs an id")
	}
	return "/domains/" + url.PathEscape(domain), nil
}
