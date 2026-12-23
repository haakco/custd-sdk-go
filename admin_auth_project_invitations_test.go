package custd

import (
	"context"
	"net/http"
	"testing"
)

func TestAuthProjectInvitationByIDUsesTypedRoutes(t *testing.T) {
	tests := []struct {
		name         string
		call         func(context.Context, *AuthProjectAdminClient, AuthProjectRequestOptions) (AuthProjectInvitationIssued, error)
		responseBody string
		wantURL      string
		wantInvite   string
		wantReplayed bool
	}{
		{
			name:         "revoke",
			call:         revokeTestInvitation,
			responseBody: `{"invitationId":"invite-1","email":"person@example.com","state":"revoked"}`,
			wantURL: "http://localhost:8080/api/v1/admin/auth-projects/project-1/" +
				"environments/environment-1/invitations/revoke",
		},
		{
			name: "redeliver",
			call: redeliverTestInvitation,
			responseBody: `{"invitation":{"invitationId":"invite-1","email":"person@example.com",` +
				`"state":"open"},"inviteUrl":"https://example.com/invite/abc","replayed":true}`,
			wantURL: "http://localhost:8080/api/v1/admin/auth-projects/project-1/" +
				"environments/environment-1/invitations/redeliver",
			wantInvite:   "https://example.com/invite/abc",
			wantReplayed: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			doer := newCaptureDoer(http.StatusOK, test.responseBody)
			doer.headers = map[string]string{requestIDHeader: "req-1"}
			client := newAdminTestClient(t, doer, "http://localhost:8080")

			var recorder MetadataRecorder
			result, err := test.call(WithMetadataRecorder(context.Background(), &recorder), client.Admin.AuthProjects, AuthProjectRequestOptions{
				OwningUserUUID: authProjectOwningUser,
				IdempotencyKey: "idem-1",
			})
			if err != nil {
				t.Fatalf("%s returned error: %v", test.name, err)
			}
			if recorder.RequestID != "req-1" {
				t.Fatalf("request id = %q", recorder.RequestID)
			}
			if result.Invitation.InvitationID != "invite-1" {
				t.Fatalf("invitation = %+v", result.Invitation)
			}
			if result.InviteURL != test.wantInvite || result.Replayed != test.wantReplayed {
				t.Fatalf("result = %+v", result)
			}

			if len(doer.requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(doer.requests))
			}
			req := doer.requests[0]
			if req.Method != http.MethodPost {
				t.Fatalf("method = %s, want %s", req.Method, http.MethodPost)
			}
			if req.URL != test.wantURL {
				t.Fatalf("url = %s, want %s", req.URL, test.wantURL)
			}
			if req.Header("Idempotency-Key") != "idem-1" {
				t.Fatalf("idempotency key header = %q", req.Header("Idempotency-Key"))
			}
			if req.Header(authProjectOwningUserHeader) != authProjectOwningUser {
				t.Fatalf("owning user header = %q", req.Header(authProjectOwningUserHeader))
			}
			body := decodeAuthProjectBody(t, req)
			if body["invitationId"] != "invite-1" {
				t.Fatalf("body = %+v", body)
			}
		})
	}
}

func TestAuthProjectInvitationWritesRefuseAMissingKey(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	if _, err := revokeTestInvitation(context.Background(), client.Admin.AuthProjects, AuthProjectRequestOptions{}); err == nil {
		t.Fatalf("RevokeInvitation without an idempotency key returned no error")
	}
	if _, err := redeliverTestInvitation(context.Background(), client.Admin.AuthProjects, AuthProjectRequestOptions{}); err == nil {
		t.Fatalf("RedeliverInvitation without an idempotency key returned no error")
	}
	if len(doer.requests) != 0 {
		t.Fatalf("requests = %d, want 0", len(doer.requests))
	}
}

func revokeTestInvitation(
	ctx context.Context, client *AuthProjectAdminClient, options AuthProjectRequestOptions,
) (AuthProjectInvitationIssued, error) {
	invitation, err := client.RevokeInvitation(
		ctx, "project-1", "environment-1", AuthProjectInvitationRevocationRequest{InvitationID: "invite-1"}, options)
	if err != nil {
		return AuthProjectInvitationIssued{}, err
	}
	return AuthProjectInvitationIssued{Invitation: *invitation}, nil
}

func redeliverTestInvitation(
	ctx context.Context, client *AuthProjectAdminClient, options AuthProjectRequestOptions,
) (AuthProjectInvitationIssued, error) {
	issued, err := client.RedeliverInvitation(
		ctx, "project-1", "environment-1", AuthProjectInvitationRedeliveryRequest{InvitationID: "invite-1"}, options)
	if err != nil {
		return AuthProjectInvitationIssued{}, err
	}
	return *issued, nil
}
