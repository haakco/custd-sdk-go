package custd

import (
	"context"
	"io"
)

var emailSurfaceRows = []surfaceRow{
	{id: "notification-api GET /api/v1/campaign-email/contacts/{companySlug}/export", path: "/api/v1/campaign-email/contacts/acme/export", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ExportContactsCSV(context.Background(), "acme", "cursor")
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/contacts/{companySlug}/segments", path: "/api/v1/campaign-email/contacts/acme/segments", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListAudienceSegments(context.Background(), "acme")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/contacts/{companySlug}/import", path: "/api/v1/campaign-email/contacts/acme/import", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ImportContactsCSV(context.Background(), "acme", []byte("email\n"))
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/contacts/{companySlug}/segments", path: "/api/v1/campaign-email/contacts/acme/segments", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CreateAudienceSegment(context.Background(), "acme", CampaignAudienceSegmentDraft{Name: "Subscribers", AudienceListID: "0193dcde-33e0-710a-a507-55fc9a4c142b", Predicates: []CampaignContactValue{}})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/journeys/{companySlug}", path: "/api/v1/campaign-email/journeys/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListJourneys(context.Background(), "acme")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/journeys/{companySlug}", path: "/api/v1/campaign-email/journeys/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CreateJourney(context.Background(), "acme", CampaignJourneyDraft{})
		return err
	}},
	{id: "notification-api PUT /api/v1/campaign-email/journeys/{companySlug}/{journeyId}", path: "/api/v1/campaign-email/journeys/acme/j1", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.SaveJourney(context.Background(), "acme", "j1", CampaignJourneyDraft{})
		return err
	}},
	{id: "notification-api PUT /api/v1/campaign-email/journeys/{companySlug}/{journeyId}/running", path: "/api/v1/campaign-email/journeys/acme/j1/running", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.RunJourney(context.Background(), "acme", "j1", CampaignJourneyRunRequest{})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/newsletters/{companySlug}", path: "/api/v1/campaign-email/newsletters/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListNewsletters(context.Background(), "acme")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/newsletters/{companySlug}", path: "/api/v1/campaign-email/newsletters/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ScheduleNewsletter(context.Background(), "acme", CampaignNewsletterRequest{})
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/newsletters/{companySlug}/{newsletterId}/cancel", path: "/api/v1/campaign-email/newsletters/acme/n1/cancel", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CancelNewsletter(context.Background(), "acme", "n1")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/contacts/{companySlug}/events", path: "/api/v1/campaign-email/contacts/acme/events", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.RecordContactEvent(context.Background(), "acme", CampaignContactEvent{})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/contacts/{companySlug}/fields", path: "/api/v1/campaign-email/contacts/acme/fields", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListContactFields(context.Background(), "acme")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/contacts/{companySlug}/fields", path: "/api/v1/campaign-email/contacts/acme/fields", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CreateContactField(context.Background(), "acme", CampaignContactField{Key: "score", Label: "Score", Type: CampaignContactInteger})
		return err
	}},
	{id: "notification-api PUT /api/v1/campaign-email/contacts/{companySlug}", path: "/api/v1/campaign-email/contacts/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.UpsertContactProfile(context.Background(), "acme", CampaignContactProfileUpdate{Email: "sample@example.test", Values: []CampaignContactValue{}})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/contacts/{companySlug}/profiles/{profileID}", path: "/api/v1/campaign-email/contacts/acme/profiles/0193dcde-33e0-710a-a507-55fc9a4c142b", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.GetContactProfile(context.Background(), "acme", "0193dcde-33e0-710a-a507-55fc9a4c142b")
		return err
	}},
	{id: "notification-api PUT /api/v1/campaign-email/signup-forms/{companySlug}", path: "/api/v1/campaign-email/signup-forms/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.SetSignupForm(context.Background(), "acme", CampaignSignupFormRequest{Enabled: false})
		return err
	}},
	{id: "notification-api PUT /api/v1/campaign-email/sending-connections/{companySlug}/{stream}", path: "/api/v1/campaign-email/sending-connections/acme/campaign", call: func(e *surfaceEnv) error {
		return e.client.Provisioning.DataSpaces.SetSendingConnection(context.Background(), "acme", SendingStreamCampaign,
			SendingConnectionRequest{From: "news@example.invalid", Token: "send-only"})
	}},
	{id: "notification-api DELETE /api/v1/campaign-email/sending-connections/{companySlug}/{stream}", path: "/api/v1/campaign-email/sending-connections/acme/transactional", call: func(e *surfaceEnv) error {
		return e.client.Provisioning.DataSpaces.RemoveSendingConnection(context.Background(), "acme", SendingStreamTransactional)
	}},
	{id: "notification-api GET /api/v1/campaign-email/signup-forms/{companySlug}", path: "/api/v1/campaign-email/signup-forms/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.GetSignupForm(context.Background(), "acme")
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/audience-lists/{companySlug}", path: "/api/v1/campaign-email/audience-lists/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListAudienceLists(context.Background(), "acme")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/audience-lists/{companySlug}", path: "/api/v1/campaign-email/audience-lists/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CreateAudienceList(context.Background(), "acme", CampaignAudienceListCreateRequest{Name: "Product News"})
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/address-checks/{companySlug}", path: "/api/v1/campaign-email/address-checks/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CheckEmailAddresses(context.Background(), "acme", CampaignEmailAddressCheckRequest{Addresses: []string{"sample@example.test"}})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/inbound-domains/{companySlug}", path: "/api/v1/campaign-email/inbound-domains/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListInboundEmailDomains(context.Background(), "acme")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/inbound-domains/{companySlug}", path: "/api/v1/campaign-email/inbound-domains/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CreateInboundEmailDomain(context.Background(), "acme", CampaignInboundEmailDomainCreateRequest{Domain: "reply.example.test"})
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/inbound-domains/{companySlug}/{domainId}/verify", path: "/api/v1/campaign-email/inbound-domains/acme/d1/verify", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.VerifyInboundEmailDomain(context.Background(), "acme", "d1")
		return err
	}},
	{id: "notification-api DELETE /api/v1/campaign-email/inbound-domains/{companySlug}/{domainId}", path: "/api/v1/campaign-email/inbound-domains/acme/d1", call: func(e *surfaceEnv) error {
		return e.client.Admin.CampaignEmail.RevokeInboundEmailDomain(context.Background(), "acme", "d1")
	}},
	{id: "notification-api POST /api/v1/campaign-email/inbound-messages/{companySlug}/erase", path: "/api/v1/campaign-email/inbound-messages/acme/erase", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.EraseInboundEmailMessages(context.Background(), "acme", CampaignInboundEmailEraseRequest{Email: "sample@example.test"})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/tracking-settings/{companySlug}", path: "/api/v1/campaign-email/tracking-settings/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.GetTrackingSettings(context.Background(), "acme")
		return err
	}},
	{id: "notification-api PUT /api/v1/campaign-email/tracking-settings/{companySlug}", path: "/api/v1/campaign-email/tracking-settings/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.UpdateTrackingSettings(context.Background(), "acme", CampaignTrackingSettingsRequest{ArchiveRetentionDays: 30})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/tracking-metrics/{companySlug}", path: "/api/v1/campaign-email/tracking-metrics/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.GetTrackingMetrics(context.Background(), "acme", CampaignTrackingMetricsFilter{
			DeliveryUUID: "del1",
			RunID:        "run1",
			JourneyID:    "j1",
		})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/archives/{companySlug}", path: "/api/v1/campaign-email/archives/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListMessageArchives(context.Background(), "acme", CampaignMessageArchiveFilter{
			Recipient:    "sample@example.test",
			DeliveryUUID: "del1",
		})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/archives/{companySlug}/{deliveryUuid}", path: "/api/v1/campaign-email/archives/acme/del1", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.GetMessageArchive(context.Background(), "acme", "del1")
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/archives/{companySlug}/export", path: "/api/v1/campaign-email/archives/acme/export", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ExportMessageArchives(context.Background(), "acme", CampaignMessageArchiveFilter{
			Recipient: "sample@example.test", DeliveryUUID: "del1",
		}, io.Discard)
		return err
	}},
	{id: "notification-api POST /campaign-email/confirmations/{companySlug}", path: "/campaign-email/confirmations/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.RequestConfirmation(context.Background(), "acme", CampaignConfirmationRequest{Email: "sample@example.test"})
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/archives/{companySlug}/erase", path: "/api/v1/campaign-email/archives/acme/erase", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.EraseMessageArchives(context.Background(), "acme", CampaignMessageArchiveEraseRequest{DeliveryUUID: "del1"})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/lead-scoring/rules/{companySlug}", path: "/api/v1/campaign-email/lead-scoring/rules/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListLeadScoreRules(context.Background(), "acme")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/lead-scoring/rules/{companySlug}", path: "/api/v1/campaign-email/lead-scoring/rules/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CreateLeadScoreRule(context.Background(), "acme", CampaignLeadScoreRuleRequest{
			Name:        "Trial started",
			TriggerKind: CampaignLeadScoreTriggerEvent,
			EventName:   "trial.started",
			Points:      10,
		})
		return err
	}},
	{id: "notification-api PUT /api/v1/campaign-email/lead-scoring/rules/{companySlug}/{ruleId}", path: "/api/v1/campaign-email/lead-scoring/rules/acme/r1", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.UpdateLeadScoreRule(context.Background(), "acme", "r1", CampaignLeadScoreRuleRequest{
			Name:        "Trial started",
			TriggerKind: CampaignLeadScoreTriggerEvent,
			EventName:   "trial.started",
			Points:      20,
		})
		return err
	}},
	{id: "notification-api DELETE /api/v1/campaign-email/lead-scoring/rules/{companySlug}/{ruleId}", path: "/api/v1/campaign-email/lead-scoring/rules/acme/r1", call: func(e *surfaceEnv) error {
		return e.client.Admin.CampaignEmail.DeleteLeadScoreRule(context.Background(), "acme", "r1")
	}},
	{id: "notification-api GET /api/v1/campaign-email/lead-scoring/scores/{companySlug}", path: "/api/v1/campaign-email/lead-scoring/scores/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListLeadScores(context.Background(), "acme", CampaignLeadScoresFilter{
			Email: "sample@example.test",
			Limit: 25,
		})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/crm-connectors/{companySlug}", path: "/api/v1/campaign-email/crm-connectors/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListCRMConnectors(context.Background(), "acme")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/crm-connectors/{companySlug}", path: "/api/v1/campaign-email/crm-connectors/acme", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.CreateCRMConnector(context.Background(), "acme", CampaignCRMConnectorRequest{
			Name:        "CRM",
			EndpointURL: "https://crm.example.test/sync",
		})
		return err
	}},
	{id: "notification-api PUT /api/v1/campaign-email/crm-connectors/{companySlug}/{connectorId}", path: "/api/v1/campaign-email/crm-connectors/acme/c1", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.UpdateCRMConnector(context.Background(), "acme", "c1", CampaignCRMConnectorRequest{
			Name:        "CRM",
			EndpointURL: "https://crm.example.test/sync",
		})
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/crm-connectors/{companySlug}/{connectorId}/revoke", path: "/api/v1/campaign-email/crm-connectors/acme/c1/revoke", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.RevokeCRMConnector(context.Background(), "acme", "c1")
		return err
	}},
	{id: "notification-api POST /api/v1/campaign-email/crm-connectors/{companySlug}/{connectorId}/sync", path: "/api/v1/campaign-email/crm-connectors/acme/c1/sync", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.QueueCRMSync(context.Background(), "acme", "c1", CampaignCRMSyncRequest{Email: "sample@example.test"})
		return err
	}},
	{id: "notification-api GET /api/v1/campaign-email/crm-connectors/{companySlug}/{connectorId}/deliveries", path: "/api/v1/campaign-email/crm-connectors/acme/c1/deliveries", call: func(e *surfaceEnv) error {
		_, err := e.client.Admin.CampaignEmail.ListCRMSyncDeliveries(context.Background(), "acme", "c1", 25)
		return err
	}},
	{
		id:   "admin-api POST /api/v1/admin/campaign-email-permissions/check",
		path: "/api/v1/admin/campaign-email-permissions/check",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.CheckPermission(context.Background(), "", CampaignEmailRecipient{})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/campaign-email-permissions/confirm",
		path: "/api/v1/admin/campaign-email-permissions/confirm",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.ConfirmPermission(context.Background(), "", CampaignEmailConfirmation{})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/campaign-email-permissions/withdraw",
		path: "/api/v1/admin/campaign-email-permissions/withdraw",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.WithdrawPermission(context.Background(), "", CampaignEmailRecipient{})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/campaign-email-revisions",
		path: "/api/v1/admin/campaign-email-revisions",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.CreateRevision(context.Background(), "", PublishCampaignEmailRevisionRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/campaign-email-revisions/{revision}",
		path: "/api/v1/admin/campaign-email-revisions/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.GetRevision(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/campaign-email-revisions/{revision}/render",
		path: "/api/v1/admin/campaign-email-revisions/a1/render",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.RenderRevision(context.Background(), "a1", CampaignRenderRequest{})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/campaign-email-revisions/{revision}/preview",
		path: "/api/v1/admin/campaign-email-revisions/a1/preview",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.PreviewRevision(context.Background(), "", "a1", CampaignRenderRequest{})
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/campaign-email-runs",
		path: "/api/v1/admin/campaign-email-runs",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.StartRun(context.Background(), "", CampaignRunScheduleRequest{AudienceListID: "0198a3b2-0000-7000-8000-000000000001"})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/campaign-email-runs/{runId}",
		path: "/api/v1/admin/campaign-email-runs/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.GetRun(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/campaign-email-runs/{runId}/cancel",
		path: "/api/v1/admin/campaign-email-runs/a1/cancel",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.CampaignEmail.CancelRun(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/email-relay/{tenantSlug}",
		path: "/api/v1/admin/email-relay/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.EmailRelay.Get(context.Background(), "a1")
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/email-relay/{tenantSlug}",
		path: "/api/v1/admin/email-relay/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.EmailRelay.Put(context.Background(), "a1", EmailRelayWriteRequest{})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/email-relay/{tenantSlug}",
		path: "/api/v1/admin/email-relay/a1",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.EmailRelay.Delete(context.Background(), "a1")
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/email-relay/{tenantSlug}/test-send",
		path: "/api/v1/admin/email-relay/a1/test-send",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.EmailRelay.TestSend(context.Background(), "a1", EmailRelayTestSendRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/sdk-usage",
		path: "/api/v1/admin/sdk-usage",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.SDKUsage.List(context.Background())
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/admin/sdk-usage/deprecations/{sdk}/{versionScope}",
		path: "/api/v1/admin/sdk-usage/deprecations/a1/a2",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.SDKUsage.PutDeprecation(context.Background(), "a1", "a2", SDKVersionDeprecationRequest{})
			return err
		},
	},
	{
		id:   "admin-api DELETE /api/v1/admin/sdk-usage/deprecations/{sdk}/{versionScope}",
		path: "/api/v1/admin/sdk-usage/deprecations/a1/a2",
		call: func(e *surfaceEnv) error {
			return e.client.Admin.SDKUsage.DeleteDeprecation(context.Background(), "a1", "a2")
		},
	},
	{
		id:   "admin-api GET /api/v1/admin/accounting/evidence",
		path: "/api/v1/admin/accounting/evidence",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AccountingEvidence.List(context.Background(), "2026-11-26", 5)
			return err
		},
	},
	{
		id:   "admin-api POST /api/v1/admin/accounting/evidence",
		path: "/api/v1/admin/accounting/evidence",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.AccountingEvidence.Create(context.Background(), AccountingEvidenceCreateRequest{})
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/notification-destinations/members",
		path: "/api/v1/notification-destinations/members",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.NotificationDestinations.Members(context.Background(), "")
			return err
		},
	},
	{
		id:   "admin-api GET /api/v1/notification-destinations/{eventSlug}",
		path: "/api/v1/notification-destinations/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.NotificationDestinations.Get(context.Background(), "", "a1")
			return err
		},
	},
	{
		id:   "admin-api PUT /api/v1/notification-destinations/{eventSlug}",
		path: "/api/v1/notification-destinations/a1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Admin.NotificationDestinations.Put(context.Background(), "", "a1", NotificationDestinationRequest{})
			return err
		},
	},
}
