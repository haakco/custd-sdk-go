package custd

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

const (
	currentAppContactsPath       = currentAppProfilePath + "/contacts"
	currentAppContactEmailsPath  = currentAppContactsPath + "/emails"
	currentAppContactPhonesPath  = currentAppContactsPath + "/phones"
	currentAppContactEmailIDPath = currentAppContactEmailsPath + "/{linkId}"
	currentAppContactPhoneIDPath = currentAppContactPhonesPath + "/{linkId}"
)

// ContactPointKind identifies whether a contact point or verification challenge is for email or phone.
type ContactPointKind string

const (
	ContactPointKindEmail ContactPointKind = "email"
	ContactPointKindPhone ContactPointKind = "phone"
)

// ContactPointList holds every email and phone contact point linked to the signed-in application user.
type ContactPointList struct {
	Emails             []ContactEmailPoint `json:"emails"`
	Phones             []ContactPhonePoint `json:"phones"`
	DefaultPhoneRegion string              `json:"defaultPhoneRegion,omitempty"`
}

// UnmarshalJSON decodes null contact lists as empty slices.
func (v *ContactPointList) UnmarshalJSON(data []byte) error {
	type plain ContactPointList
	if err := json.Unmarshal(data, (*plain)(v)); err != nil {
		return err
	}
	if v.Emails == nil {
		v.Emails = []ContactEmailPoint{}
	}
	if v.Phones == nil {
		v.Phones = []ContactPhonePoint{}
	}
	return nil
}

// ConfirmContactVerificationRequest submits a one-time verification code for a linked email or phone.
type ConfirmContactVerificationRequest struct {
	Code string `json:"code"`
}

// String hides the one-time verification code from formatted output.
func (ConfirmContactVerificationRequest) String() string {
	return "ConfirmContactVerificationRequest{Code:[REDACTED]}"
}

// GoString hides the one-time verification code from %#v output.
func (ConfirmContactVerificationRequest) GoString() string {
	return "custd.ConfirmContactVerificationRequest{Code:\"[REDACTED]\"}"
}

// LogValue hides the one-time verification code from structured logs.
func (ConfirmContactVerificationRequest) LogValue() slog.Value {
	return slog.StringValue("[REDACTED]")
}

// ContactVerificationChallengeResponse describes an active email or phone verification challenge.
type ContactVerificationChallengeResponse struct {
	ContactKind ContactPointKind `json:"contactKind"`
	LinkID      string           `json:"linkId"`
	Destination string           `json:"destination"`
	ExpiresAt   time.Time        `json:"expiresAt"`
	LastSentAt  time.Time        `json:"lastSentAt"`
}

// ListCurrentAppProfileContacts sends GET /api/v1/app/profile/contacts.
func (c *CustdClient) ListCurrentAppProfileContacts(ctx context.Context, token string) (*ContactPointList, error) {
	return callFor[ContactPointList](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodGet, path: currentAppContactsPath,
		token: token,
	})
}

// AddCurrentAppProfileEmail sends POST /api/v1/app/profile/contacts/emails.
func (c *CustdClient) AddCurrentAppProfileEmail(
	ctx context.Context, token string, req AddContactEmailRequest,
) (*ContactEmailPoint, error) {
	return callFor[ContactEmailPoint](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodPost, path: currentAppContactEmailsPath,
		token: token,
		body:  req,
	})
}

// RemoveCurrentAppProfileEmail sends DELETE /api/v1/app/profile/contacts/emails/{linkId}.
func (c *CustdClient) RemoveCurrentAppProfileEmail(
	ctx context.Context, token, linkID string,
) (*ContactPointList, error) {
	return callFor[ContactPointList](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodDelete, path: currentAppContactEmailIDPath,
		values: []string{linkID},
		token:  token,
	})
}

// PromoteCurrentAppProfileEmail sends POST /api/v1/app/profile/contacts/emails/{linkId}/primary.
func (c *CustdClient) PromoteCurrentAppProfileEmail(
	ctx context.Context, token, linkID string,
) (*ContactEmailPoint, error) {
	return callFor[ContactEmailPoint](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodPost, path: currentAppContactEmailIDPath + "/primary",
		values: []string{linkID},
		token:  token,
	})
}

// StartCurrentAppProfileEmailVerification sends POST /api/v1/app/profile/contacts/emails/{linkId}/verify.
func (c *CustdClient) StartCurrentAppProfileEmailVerification(
	ctx context.Context, token, linkID string,
) (*ContactVerificationChallengeResponse, error) {
	return callFor[ContactVerificationChallengeResponse](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodPost, path: currentAppContactEmailIDPath + "/verify",
		values: []string{linkID},
		token:  token,
	})
}

// ConfirmCurrentAppProfileEmailVerification sends POST /api/v1/app/profile/contacts/emails/{linkId}/verify/confirm.
func (c *CustdClient) ConfirmCurrentAppProfileEmailVerification(
	ctx context.Context, token, linkID string, req ConfirmContactVerificationRequest,
) (*ContactEmailPoint, error) {
	return callFor[ContactEmailPoint](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodPost, path: currentAppContactEmailIDPath + "/verify/confirm",
		values: []string{linkID},
		token:  token,
		body:   req,
	})
}

// AddCurrentAppProfilePhone sends POST /api/v1/app/profile/contacts/phones.
func (c *CustdClient) AddCurrentAppProfilePhone(
	ctx context.Context, token string, req AddContactPhoneRequest,
) (*ContactPhonePoint, error) {
	return callFor[ContactPhonePoint](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodPost, path: currentAppContactPhonesPath,
		token: token,
		body:  req,
	})
}

// RemoveCurrentAppProfilePhone sends DELETE /api/v1/app/profile/contacts/phones/{linkId}.
func (c *CustdClient) RemoveCurrentAppProfilePhone(
	ctx context.Context, token, linkID string,
) (*ContactPointList, error) {
	return callFor[ContactPointList](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodDelete, path: currentAppContactPhoneIDPath,
		values: []string{linkID},
		token:  token,
	})
}

// PromoteCurrentAppProfilePhone sends POST /api/v1/app/profile/contacts/phones/{linkId}/primary.
func (c *CustdClient) PromoteCurrentAppProfilePhone(
	ctx context.Context, token, linkID string,
) (*ContactPhonePoint, error) {
	return callFor[ContactPhonePoint](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodPost, path: currentAppContactPhoneIDPath + "/primary",
		values: []string{linkID},
		token:  token,
	})
}

// StartCurrentAppProfilePhoneVerification sends POST /api/v1/app/profile/contacts/phones/{linkId}/verify.
func (c *CustdClient) StartCurrentAppProfilePhoneVerification(
	ctx context.Context, token, linkID string,
) (*ContactVerificationChallengeResponse, error) {
	return callFor[ContactVerificationChallengeResponse](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodPost, path: currentAppContactPhoneIDPath + "/verify",
		values: []string{linkID},
		token:  token,
	})
}

// ConfirmCurrentAppProfilePhoneVerification sends POST /api/v1/app/profile/contacts/phones/{linkId}/verify/confirm.
func (c *CustdClient) ConfirmCurrentAppProfilePhoneVerification(
	ctx context.Context, token, linkID string, req ConfirmContactVerificationRequest,
) (*ContactPhonePoint, error) {
	return callFor[ContactPhonePoint](ctx, c, apiCall{
		surface: profileSurface, method: http.MethodPost, path: currentAppContactPhoneIDPath + "/verify/confirm",
		values: []string{linkID},
		token:  token,
		body:   req,
	})
}
