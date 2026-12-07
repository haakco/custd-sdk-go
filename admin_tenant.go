package custd

// AdminTenantPurpose is why a tenant exists.
type AdminTenantPurpose string

const (
	AdminTenantPurposeCustomer       AdminTenantPurpose = "customer"
	AdminTenantPurposeGeneratedProof AdminTenantPurpose = "generated_proof"
)

type AdminTenantCreate struct {
	Slug        string `json:"slug"`
	CompanyName string `json:"companyName"`
	// Purpose is required by the server: a tenant created without one cannot be told apart
	// from a generated proof tenant.
	Purpose AdminTenantPurpose `json:"purpose,omitempty"`
	// OwnerEmail names the first owner, who is invited if they have no Custd sign-in yet.
	OwnerEmail string `json:"ownerEmail,omitempty"`
}

type AdminTenant struct {
	CompanyID   int64  `json:"companyId"`
	CompanyUUID string `json:"companyUuid"`
	Slug        string `json:"slug"`
	CompanyName string `json:"companyName"`
	Enabled     bool   `json:"enabled"`
	// Purpose names what the tenant was provisioned for: a real customer, or a generated
	// proof tenant that must not be treated as one.
	Purpose AdminTenantPurpose `json:"purpose"`
	// AutoCreateEnvironments reports whether ingest may create an environment value the
	// first time it sees one.
	AutoCreateEnvironments bool `json:"autoCreateEnvironments"`
	// Owners are the emails of the people who own the company.
	Owners []string `json:"owners"`
	// ParentSlug is the company that controls this one, when it is a data space.
	ParentSlug string `json:"parentSlug,omitempty"`
}

type AdminTenantList struct {
	Tenants []AdminTenant `json:"tenants"`
}
