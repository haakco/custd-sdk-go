package custd

import (
	"fmt"
	"regexp"
	"strings"
)

// DataScopeCodePattern is the shape of an immutable external scope or resource
// code. The codes are stable identifiers (for example "acme-store",
// "srv-01"), not free text.
var DataScopeCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]*$`)

// dataScopeUUIDPattern matches a canonical RFC 4122 UUID, the external identity
// configuration surfaces address scopes, resources and human principals by.
var dataScopeUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Validate mirrors the server's request validation: a bounded immutable code and
// a bounded display name. It rejects locally what the server would reject anyway.
func (r DataScopeCreateRequest) Validate() error {
	if !ValidDataScopeCode(r.Code) {
		return fmt.Errorf("custd: data scope code must be 1-128 characters matching %s", DataScopeCodePattern.String())
	}
	if !ValidDataScopeName(r.Name) {
		return fmt.Errorf("custd: data scope name must be 1-100 characters")
	}
	return nil
}

// Validate mirrors the server: at least one field, and every supplied field valid.
func (r DataScopeUpdateRequest) Validate() error {
	return validateDataScopeUpdate(r.Name, r.Status)
}

// Validate mirrors the server's request validation.
func (r DataScopeResourceCreateRequest) Validate() error {
	if !ValidDataScopeCode(r.Code) {
		return fmt.Errorf("custd: data scope resource code must be 1-128 characters matching %s", DataScopeCodePattern.String())
	}
	if !ValidDataScopeName(r.Name) {
		return fmt.Errorf("custd: data scope resource name must be 1-100 characters")
	}
	return nil
}

// Validate mirrors the server: at least one field, and every supplied field valid.
func (r DataScopeResourceUpdateRequest) Validate() error {
	return validateDataScopeUpdate(r.Name, r.Status)
}

// Validate enforces the closed human/machine shape: exactly one identity, in the
// field that identity belongs to. It is a shape check only; the server is the
// authority on which principals exist and what they may hold.
func (p DataScopePrincipalRef) Validate() error {
	switch p.Kind {
	case DataScopePrincipalHuman:
		if !isDataScopeUUID(p.UserUUID) || p.ClientID != "" {
			return fmt.Errorf("custd: a human principal requires userUuid and no clientId")
		}
	case DataScopePrincipalMachine:
		if !validDataScopeClientID(p.ClientID) || p.UserUUID != "" {
			return fmt.Errorf("custd: a machine principal requires a bounded clientId and no userUuid")
		}
	default:
		return fmt.Errorf("custd: data scope principal kind must be %q or %q",
			DataScopePrincipalHuman, DataScopePrincipalMachine)
	}
	return nil
}

// Key returns a stable, non-secret identity string for the closed principal.
func (p DataScopePrincipalRef) Key() string {
	if p.Kind == DataScopePrincipalMachine {
		return "machine:" + p.ClientID
	}
	return "human:" + p.UserUUID
}

// Validate enforces the explicit target mapping: parent has neither reference,
// sub-client has a scope only, resource has both.
func (t DataScopeGrantTarget) Validate() error {
	switch t.Kind {
	case DataScopeGrantTargetParent:
		if t.ScopeUUID != "" || t.ResourceUUID != "" {
			return fmt.Errorf("custd: a parent target carries no scope or resource")
		}
	case DataScopeGrantTargetSubClient:
		if !isDataScopeUUID(t.ScopeUUID) || t.ResourceUUID != "" {
			return fmt.Errorf("custd: a sub_client target requires scopeUuid and no resourceUuid")
		}
	case DataScopeGrantTargetResource:
		if !isDataScopeUUID(t.ScopeUUID) || !isDataScopeUUID(t.ResourceUUID) {
			return fmt.Errorf("custd: a resource target requires scopeUuid and resourceUuid")
		}
	default:
		return fmt.Errorf("custd: data scope grant target kind must be %q, %q or %q",
			DataScopeGrantTargetParent, DataScopeGrantTargetSubClient, DataScopeGrantTargetResource)
	}
	return nil
}

// Validate checks the principal, target and action together, mirroring the
// server's grant contract. It makes no authorization decision; the server
// decides what a principal may hold.
func (g DataScopeGrant) Validate() error {
	if err := g.Principal.Validate(); err != nil {
		return err
	}
	if err := g.Target.Validate(); err != nil {
		return err
	}
	if !g.Action.Valid() {
		return fmt.Errorf("custd: data scope action must be %q or %q", DataScopeActionRead, DataScopeActionWrite)
	}
	return nil
}

func newDataScopeAdminClient(admin *AdminClient) *DataScopeAdminClient {
	return &DataScopeAdminClient{admin: admin}
}

func validateDataScopeUpdate(name *string, status DataScopeStatus) error {
	if name == nil && status == "" {
		return fmt.Errorf("custd: data scope update requires a name or a status")
	}
	if name != nil && !ValidDataScopeName(*name) {
		return fmt.Errorf("custd: data scope name must be 1-100 characters")
	}
	if status != "" && !status.Valid() {
		return fmt.Errorf("custd: data scope status must be %q or %q",
			DataScopeStatusActive, DataScopeStatusDisabled)
	}
	return nil
}

// maxDataScopeClientIDLength matches the server's OAuth producer client ID bound,
// which includes already-issued credentials longer than a scope code.
const maxDataScopeClientIDLength = 255

// validDataScopeClientID applies the server's machine principal rule: a non-empty
// client ID of at most 255 bytes with no surrounding whitespace. It is not a scope code.
func validDataScopeClientID(value string) bool {
	return value != "" && len(value) <= maxDataScopeClientIDLength && value == strings.TrimSpace(value)
}

// ValidDataScopeCode reports whether value is a valid immutable external scope
// or resource code.
func ValidDataScopeCode(value string) bool {
	return len(value) >= 1 && len(value) <= 128 && DataScopeCodePattern.MatchString(value)
}

// ValidDataScopeName reports whether value is a valid mutable display name.
func ValidDataScopeName(value string) bool {
	trimmed := strings.TrimSpace(value)
	return len(trimmed) >= 1 && len(trimmed) <= 100
}

func isDataScopeUUID(value string) bool {
	return dataScopeUUIDPattern.MatchString(value)
}
