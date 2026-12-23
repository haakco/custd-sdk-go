package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestCampaignRelease6OperationsEncodePathsBodiesAndQueries(t *testing.T) {
	ctx := context.Background()
	const company = "agency store/001"
	const escapedCompany = "agency%20store%2F001"
	const base = "https://custd.example/api/v1/campaign-email"

	doer := newCaptureDoer(http.StatusOK, `{"results":[{"input":"Sam@Example.Test","normalizedEmail":"sam@example.test","status":"valid","reason":"mx_found","isRole":false,"checkedAt":"2026-12-11T10:00:00Z"}]}`)
	client := newAdminTestClient(t, doer, "https://custd.example/").Admin.CampaignEmail

	checked, err := client.CheckEmailAddresses(ctx, company, CampaignEmailAddressCheckRequest{Addresses: []string{"Sam@Example.Test"}})
	if err != nil || len(checked.Results) != 1 || checked.Results[0].Status != CampaignEmailAddressValid {
		t.Fatalf("check email addresses: %+v, %v", checked, err)
	}

	const domainJSON = `{"uuid":"dom/1","domain":"reply.example.test","companyDomain":"example.test","proofRecord":{"type":"TXT","name":"_custd-challenge.example.test","value":"custd-domain-verification=tok"},"emitContactEvent":true,"deliverWebhook":false,"retentionDays":14,"createdAt":"2026-12-11T10:00:00Z","updatedAt":"2026-12-11T10:00:00Z"}`
	doer.body = `{"domains":[` + domainJSON + `]}`
	domains, err := client.ListInboundEmailDomains(ctx, company)
	if err != nil || len(domains.Domains) != 1 || domains.Domains[0].Domain != "reply.example.test" {
		t.Fatalf("list inbound domains: %+v, %v", domains, err)
	}

	emit := true
	deliver := false
	doer.status, doer.body = http.StatusCreated, domainJSON
	createdDomain, err := client.CreateInboundEmailDomain(ctx, company, CampaignInboundEmailDomainCreateRequest{
		Domain:           "reply.example.test",
		EmitContactEvent: &emit,
		DeliverWebhook:   &deliver,
		RetentionDays:    new(int64(14)),
	})
	if err != nil || createdDomain.UUID != "dom/1" {
		t.Fatalf("create inbound domain: %+v, %v", createdDomain, err)
	}

	doer.status, doer.body = http.StatusOK, domainJSON
	verified, err := client.VerifyInboundEmailDomain(ctx, company, "dom/1")
	if err != nil || verified.VerifiedAt != nil || verified.CompanyDomain != "example.test" || verified.ProofRecord == nil ||
		*verified.ProofRecord != (CompanyDomainRecord{Type: "TXT", Name: "_custd-challenge.example.test", Value: "custd-domain-verification=tok"}) {
		t.Fatalf("verify inbound domain: %+v, %v", verified, err)
	}

	doer.status, doer.body = http.StatusNoContent, ""
	if err := client.RevokeInboundEmailDomain(ctx, company, "dom/1"); err != nil {
		t.Fatalf("revoke inbound domain: %v", err)
	}

	doer.status, doer.body = http.StatusOK, `{"deleted":2}`
	erasedInbound, err := client.EraseInboundEmailMessages(ctx, company, CampaignInboundEmailEraseRequest{Email: "sam@example.test"})
	if err != nil || erasedInbound.Deleted != 2 {
		t.Fatalf("erase inbound messages: %+v, %v", erasedInbound, err)
	}

	const settingsJSON = `{"trackingEnabled":true,"openTrackingEnabled":true,"clickTrackingEnabled":false,"brandedBaseUrl":"https://track.example.test","archiveEnabled":true,"archiveRetentionDays":30,"operatorArchiveAllowed":true}`
	doer.body = settingsJSON
	settings, err := client.GetTrackingSettings(ctx, company)
	if err != nil || !settings.TrackingEnabled || settings.BrandedBaseURL != "https://track.example.test" {
		t.Fatalf("get tracking settings: %+v, %v", settings, err)
	}
	updatedSettings, err := client.UpdateTrackingSettings(ctx, company, CampaignTrackingSettingsRequest{
		TrackingEnabled:      new(true),
		OpenTrackingEnabled:  new(true),
		ClickTrackingEnabled: new(false),
		BrandedBaseURL:       "https://track.example.test",
		ArchiveEnabled:       new(true),
		ArchiveRetentionDays: 30,
	})
	if err != nil || updatedSettings.ArchiveRetentionDays != 30 {
		t.Fatalf("update tracking settings: %+v, %v", updatedSettings, err)
	}

	doer.body = `{"deliveryUuid":"del/1","runId":"run-1","journeyId":"j-1","counts":{"humanOpens":3,"automatedOpens":1,"humanClicks":2,"automatedClicks":0}}`
	metrics, err := client.GetTrackingMetrics(ctx, company, CampaignTrackingMetricsFilter{
		DeliveryUUID: "del/1",
		RunID:        "run-1",
		JourneyID:    "j-1",
	})
	if err != nil || metrics.Counts.HumanOpens != 3 {
		t.Fatalf("get tracking metrics: %+v, %v", metrics, err)
	}
	if _, err := client.GetTrackingMetrics(ctx, company, CampaignTrackingMetricsFilter{}); err != nil {
		t.Fatalf("get unfiltered tracking metrics: %v", err)
	}

	const archiveItemJSON = `{"deliveryUuid":"del/1","messageUuid":"msg-1","templateId":"welcome","recipientEmail":"sam@example.test","fromAddress":"news@example.test","subject":"Hello","compressedBytes":256,"sentAt":"2026-12-11T10:00:00Z","expiresAt":"2027-01-10T10:00:00Z"}`
	doer.body = `{"items":[` + archiveItemJSON + `]}`
	archives, err := client.ListMessageArchives(ctx, company, CampaignMessageArchiveFilter{
		Recipient:    "sam@example.test",
		DeliveryUUID: "del/1",
	})
	if err != nil || len(archives.Items) != 1 || archives.Items[0].CompressedBytes != 256 {
		t.Fatalf("list message archives: %+v, %v", archives, err)
	}

	doer.body = `{"deliveryUuid":"del/1","messageUuid":"msg-1","templateId":"welcome","recipientEmail":"sam@example.test","fromAddress":"news@example.test","subject":"Hello","compressedBytes":256,"sentAt":"2026-12-11T10:00:00Z","expiresAt":"2027-01-10T10:00:00Z","html":"<p>Hi</p>","text":"Hi"}`
	archiveDetail, err := client.GetMessageArchive(ctx, company, "del/1")
	if err != nil || archiveDetail.HTML != "<p>Hi</p>" || archiveDetail.Text != "Hi" {
		t.Fatalf("get message archive: %+v, %v", archiveDetail, err)
	}

	doer.body = `{"erasedCount":1}`
	erasedArchives, err := client.EraseMessageArchives(ctx, company, CampaignMessageArchiveEraseRequest{DeliveryUUID: "del/1"})
	if err != nil || erasedArchives.ErasedCount != 1 {
		t.Fatalf("erase message archives: %+v, %v", erasedArchives, err)
	}

	wantRequests := []struct{ method, url, body string }{
		{http.MethodPost, base + "/address-checks/" + escapedCompany, `{"addresses":["Sam@Example.Test"]}`},
		{http.MethodGet, base + "/inbound-domains/" + escapedCompany, ""},
		{http.MethodPost, base + "/inbound-domains/" + escapedCompany, `{"domain":"reply.example.test","emitContactEvent":true,"deliverWebhook":false,"retentionDays":14}`},
		{http.MethodPost, base + "/inbound-domains/" + escapedCompany + "/dom%2F1/verify", ""},
		{http.MethodDelete, base + "/inbound-domains/" + escapedCompany + "/dom%2F1", ""},
		{http.MethodPost, base + "/inbound-messages/" + escapedCompany + "/erase", `{"email":"sam@example.test"}`},
		{http.MethodGet, base + "/tracking-settings/" + escapedCompany, ""},
		{http.MethodPut, base + "/tracking-settings/" + escapedCompany, `{"trackingEnabled":true,"openTrackingEnabled":true,"clickTrackingEnabled":false,"brandedBaseUrl":"https://track.example.test","archiveEnabled":true,"archiveRetentionDays":30}`},
		{http.MethodGet, base + "/tracking-metrics/" + escapedCompany + "?deliveryUuid=del%2F1&journeyId=j-1&runId=run-1", ""},
		{http.MethodGet, base + "/tracking-metrics/" + escapedCompany, ""},
		{http.MethodGet, base + "/archives/" + escapedCompany + "?deliveryUuid=del%2F1&recipient=sam%40example.test", ""},
		{http.MethodGet, base + "/archives/" + escapedCompany + "/del%2F1", ""},
		{http.MethodPost, base + "/archives/" + escapedCompany + "/erase", `{"deliveryUuid":"del/1"}`},
	}
	assertCapturedRequests(t, doer.requests, wantRequests)
}

func TestCampaignRelease7OperationsAndJourneyFields(t *testing.T) {
	ctx := context.Background()
	const company = "agency store/001"
	const escapedCompany = "agency%20store%2F001"
	const base = "https://custd.example/api/v1/campaign-email"

	const ruleJSON = `{"uuid":"rule/1","name":"Trial started","enabled":true,"triggerKind":"event","eventName":"trial.started","points":15,"maxPerContact":2,"createdAt":"2026-12-11T10:00:00Z","updatedAt":"2026-12-11T10:00:00Z"}`
	doer := newCaptureDoer(http.StatusOK, `{"rules":[`+ruleJSON+`]}`)
	client := newAdminTestClient(t, doer, "https://custd.example/").Admin.CampaignEmail

	rules, err := client.ListLeadScoreRules(ctx, company)
	if err != nil || len(rules.Rules) != 1 || rules.Rules[0].Points != 15 {
		t.Fatalf("list lead score rules: %+v, %v", rules, err)
	}

	enabled := true
	maxPerContact := 2
	ruleReq := CampaignLeadScoreRuleRequest{
		Name:          "Trial started",
		Enabled:       &enabled,
		TriggerKind:   CampaignLeadScoreTriggerEvent,
		EventName:     "trial.started",
		Points:        15,
		MaxPerContact: new(int64(maxPerContact)),
	}
	doer.status, doer.body = http.StatusCreated, ruleJSON
	createdRule, err := client.CreateLeadScoreRule(ctx, company, ruleReq)
	if err != nil || createdRule.UUID != "rule/1" {
		t.Fatalf("create lead score rule: %+v, %v", createdRule, err)
	}

	doer.status, doer.body = http.StatusOK, ruleJSON
	updatedRule, err := client.UpdateLeadScoreRule(ctx, company, "rule/1", ruleReq)
	if err != nil || updatedRule.TriggerKind != CampaignLeadScoreTriggerEvent {
		t.Fatalf("update lead score rule: %+v, %v", updatedRule, err)
	}

	doer.status, doer.body = http.StatusNoContent, ""
	if err := client.DeleteLeadScoreRule(ctx, company, "rule/1"); err != nil {
		t.Fatalf("delete lead score rule: %v", err)
	}

	doer.status, doer.body = http.StatusOK, `{"scores":[{"email":"sam@example.test","score":45,"updatedAt":"2026-12-11T10:00:00Z"}]}`
	scores, err := client.ListLeadScores(ctx, company, CampaignLeadScoresFilter{Email: "sam@example.test", Limit: 10})
	if err != nil || len(scores.Scores) != 1 || scores.Scores[0].Score != 45 {
		t.Fatalf("list lead scores: %+v, %v", scores, err)
	}
	if _, err := client.ListLeadScores(ctx, company, CampaignLeadScoresFilter{}); err != nil {
		t.Fatalf("list unfiltered lead scores: %v", err)
	}

	const connectorJSON = `{"uuid":"crm/1","name":"Sales CRM","endpointUrl":"https://crm.example.test/sync","authHeaderName":"Authorization","hasCredential":true,"fieldMapping":{"contact_email":"email","lead_score":"score"},"enabled":true,"createdAt":"2026-12-11T10:00:00Z","updatedAt":"2026-12-11T10:00:00Z"}`
	doer.body = `{"connectors":[` + connectorJSON + `]}`
	connectors, err := client.ListCRMConnectors(ctx, company)
	if err != nil || len(connectors.Connectors) != 1 || !connectors.Connectors[0].HasCredential {
		t.Fatalf("list crm connectors: %+v, %v", connectors, err)
	}

	connectorReq := CampaignCRMConnectorRequest{
		Name:         "Sales CRM",
		EndpointURL:  "https://crm.example.test/sync",
		Credential:   "Bearer secret",
		FieldMapping: map[string]string{"contact_email": "email"},
		Enabled:      &enabled,
	}
	doer.status, doer.body = http.StatusCreated, connectorJSON
	createdConnector, err := client.CreateCRMConnector(ctx, company, connectorReq)
	if err != nil || createdConnector.UUID != "crm/1" {
		t.Fatalf("create crm connector: %+v, %v", createdConnector, err)
	}

	doer.status, doer.body = http.StatusOK, connectorJSON
	updatedConnector, err := client.UpdateCRMConnector(ctx, company, "crm/1", connectorReq)
	if err != nil || updatedConnector.AuthHeaderName != "Authorization" {
		t.Fatalf("update crm connector: %+v, %v", updatedConnector, err)
	}

	revokedConnector, err := client.RevokeCRMConnector(ctx, company, "crm/1")
	if err != nil || revokedConnector.UUID != "crm/1" {
		t.Fatalf("revoke crm connector: %+v, %v", revokedConnector, err)
	}

	const deliveryJSON = `{"uuid":"sync-1","connectorId":"crm/1","idempotencyKey":"idem-1","email":"sam@example.test","payloadHash":"abc123","state":"pending","attemptCount":0,"createdAt":"2026-12-11T10:00:00Z","updatedAt":"2026-12-11T10:00:00Z"}`
	doer.status, doer.body = http.StatusAccepted, deliveryJSON
	queued, err := client.QueueCRMSync(ctx, company, "crm/1", CampaignCRMSyncRequest{
		Email:          "sam@example.test",
		IdempotencyKey: "idem-1",
	})
	if err != nil || queued.State != CampaignCRMSyncDeliveryPending {
		t.Fatalf("queue crm sync: %+v, %v", queued, err)
	}

	doer.status, doer.body = http.StatusOK, `{"deliveries":[`+deliveryJSON+`]}`
	deliveries, err := client.ListCRMSyncDeliveries(ctx, company, "crm/1", 20)
	if err != nil || len(deliveries.Deliveries) != 1 || deliveries.Deliveries[0].IdempotencyKey != "idem-1" {
		t.Fatalf("list crm sync deliveries: %+v, %v", deliveries, err)
	}
	if _, err := client.ListCRMSyncDeliveries(ctx, company, "crm/1", 0); err != nil {
		t.Fatalf("list crm sync deliveries default limit: %v", err)
	}

	wantRequests := []struct{ method, url, body string }{
		{http.MethodGet, base + "/lead-scoring/rules/" + escapedCompany, ""},
		{http.MethodPost, base + "/lead-scoring/rules/" + escapedCompany, `{"name":"Trial started","enabled":true,"triggerKind":"event","eventName":"trial.started","points":15,"maxPerContact":2}`},
		{http.MethodPut, base + "/lead-scoring/rules/" + escapedCompany + "/rule%2F1", `{"name":"Trial started","enabled":true,"triggerKind":"event","eventName":"trial.started","points":15,"maxPerContact":2}`},
		{http.MethodDelete, base + "/lead-scoring/rules/" + escapedCompany + "/rule%2F1", ""},
		{http.MethodGet, base + "/lead-scoring/scores/" + escapedCompany + "?email=sam%40example.test&limit=10", ""},
		{http.MethodGet, base + "/lead-scoring/scores/" + escapedCompany, ""},
		{http.MethodGet, base + "/crm-connectors/" + escapedCompany, ""},
		{http.MethodPost, base + "/crm-connectors/" + escapedCompany, `{"name":"Sales CRM","endpointUrl":"https://crm.example.test/sync","credential":"Bearer secret","fieldMapping":{"contact_email":"email"},"enabled":true}`},
		{http.MethodPut, base + "/crm-connectors/" + escapedCompany + "/crm%2F1", `{"name":"Sales CRM","endpointUrl":"https://crm.example.test/sync","credential":"Bearer secret","fieldMapping":{"contact_email":"email"},"enabled":true}`},
		{http.MethodPost, base + "/crm-connectors/" + escapedCompany + "/crm%2F1/revoke", ""},
		{http.MethodPost, base + "/crm-connectors/" + escapedCompany + "/crm%2F1/sync", `{"email":"sam@example.test","idempotencyKey":"idem-1"}`},
		{http.MethodGet, base + "/crm-connectors/" + escapedCompany + "/crm%2F1/deliveries?limit=20", ""},
		{http.MethodGet, base + "/crm-connectors/" + escapedCompany + "/crm%2F1/deliveries", ""},
	}
	assertCapturedRequests(t, doer.requests, wantRequests)

	minEntry := 50
	minStep := 75
	draft := CampaignJourneyDraft{
		Name: "Qualified leads",
		Definition: CampaignJourneyDefinition{
			Entry: CampaignJourneyEntry{Kind: CampaignJourneyScore, MinScore: new(int64(minEntry))},
			Steps: []CampaignJourneyStep{
				{ID: "check", Kind: CampaignJourneyCondition, MinScore: new(int64(minStep)), Otherwise: "done"},
				{ID: "slack", Kind: CampaignJourneyNotifySlack, MessageTitle: "Hot lead", MessageBody: "Reached score threshold"},
				{ID: "hook", Kind: CampaignJourneyNotifyWebhook, WebhookEvent: "lead.qualified"},
				{ID: "crm", Kind: CampaignJourneySyncCRM, ConnectorID: "0193dcde-33e0-710a-a507-55fc9a4c142b"},
				{ID: "done", Kind: CampaignJourneyExit},
			},
		},
	}
	encoded, err := json.Marshal(draft)
	if err != nil {
		t.Fatalf("marshal release 7 journey: %v", err)
	}
	var decoded CampaignJourneyDraft
	if err := unmarshalStrict(encoded, &decoded); err != nil {
		t.Fatalf("strict unmarshal release 7 journey: %v", err)
	}
	if decoded.Definition.Entry.Kind != CampaignJourneyScore || decoded.Definition.Entry.MinScore == nil || *decoded.Definition.Entry.MinScore != 50 {
		t.Fatalf("decoded entry = %+v", decoded.Definition.Entry)
	}
	if decoded.Definition.Steps[1].MessageTitle != "Hot lead" || decoded.Definition.Steps[2].WebhookEvent != "lead.qualified" || decoded.Definition.Steps[3].ConnectorID == "" {
		t.Fatalf("decoded steps = %+v", decoded.Definition.Steps)
	}
}

func assertCapturedRequests(t *testing.T, got []*fakeRequest, want []struct{ method, url, body string }) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("sent %d requests, want %d", len(got), len(want))
	}
	for i, expected := range want {
		actual := got[i]
		if actual.Method != expected.method || actual.URL != expected.url || !sameJSON(string(actual.Body), expected.body) {
			t.Errorf("request %d: got %s %s %s, want %s %s %s",
				i, actual.Method, actual.URL, actual.Body, expected.method, expected.url, expected.body)
		}
	}
}
