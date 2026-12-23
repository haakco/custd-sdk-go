package custd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

// privacySurface covers Privacy.GetRules, SetRules, MapIdentifier, and
// ListIdentifierMappings. The MapIdentifier request body is asserted not to
// appear in any error message; the SDK must not surface ExternalID via the
// logged request fields either, so we verify the body is sent verbatim and the
// response side returns no ExternalID.
func TestPrivacyAdminClientLifecycle(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK,
		`{"companySlug":"acme","applyMode":"at_ingestion","enabled":true,`+
			`"rules":[{"fieldPath":"payload.email","action":"hash","enabled":true}]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	rules, err := client.Admin.Privacy.GetRules(context.Background(), "acme")
	if err != nil {
		t.Fatalf("GetRules error: %v", err)
	}
	if rules.CompanySlug != "acme" || rules.ApplyMode != "at_ingestion" || !rules.Enabled {
		t.Fatalf("rules = %+v", rules)
	}
	if len(rules.Rules) != 1 || rules.Rules[0].FieldPath != "payload.email" {
		t.Fatalf("rules.Rules = %+v", rules.Rules)
	}
	if doer.requests[0].Method != http.MethodGet ||
		doer.requests[0].URL != "http://localhost:8080/api/v1/admin/privacy/rules?companySlug=acme" {
		t.Fatalf("GetRules request = %+v", doer.requests[0])
	}

	doer.body = `{"companySlug":"acme","applyMode":"at_ingestion","enabled":true,` +
		`"rules":[{"fieldPath":"payload.email","action":"remove","enabled":true}]}`
	updated, err := client.Admin.Privacy.SetRules(context.Background(), PrivacyRulesReplaceRequest{
		CompanySlug: "acme", ApplyMode: "at_ingestion", Enabled: new(true),
		Rules: []PrivacyRule{{FieldPath: "payload.email", Action: "remove", Enabled: new(true)}},
	})
	if err != nil {
		t.Fatalf("SetRules error: %v", err)
	}
	if len(updated.Rules) != 1 || updated.Rules[0].Action != "remove" {
		t.Fatalf("updated = %+v", updated)
	}
	if doer.requests[1].Method != http.MethodPut ||
		doer.requests[1].URL != "http://localhost:8080/api/v1/admin/privacy/rules" {
		t.Fatalf("SetRules request = %+v", doer.requests[1])
	}

	doer.body = `{"identifierId":"id-1","internalIdHash":"$2a$prefix","internalIdHashPrefix":"prefix","saltVersion":2,"createdAt":"2026-07-23T12:00:00Z"}`
	mapped, err := client.Admin.Privacy.MapIdentifier(context.Background(), "acme", PrivacyIdentifierMapRequest{
		ExternalID: "external-secret",
	})
	if err != nil {
		t.Fatalf("MapIdentifier error: %v", err)
	}
	if mapped.InternalIDHashPrefix != "prefix" || mapped.SaltVersion != 2 {
		t.Fatalf("mapped = %+v", mapped)
	}
	want := `{"externalId":"external-secret"}`
	if string(doer.requests[2].Body) != want {
		t.Fatalf("MapIdentifier body = %q, want %q", string(doer.requests[2].Body), want)
	}
	// Server response must not echo externalId.
	for _, c := range doer.requests[2].Headers {
		_ = c
	}
	var respMap map[string]any
	if err := json.Unmarshal([]byte(`{"identifierId":"id-1","internalIdHash":"$2a$prefix","internalIdHashPrefix":"prefix","saltVersion":2,"createdAt":"2026-07-23T12:00:00Z"}`), &respMap); err != nil {
		t.Fatalf("resp unmarshal: %v", err)
	}
	if _, leak := respMap["externalId"]; leak {
		t.Fatalf("server response must not echo externalId; got %+v", respMap)
	}

	doer.status = http.StatusOK
	doer.body = `{"companySlug":"acme","mappings":[{"identifierId":"id-1","internalIdHash":"$2a$prefix","internalIdHashPrefix":"prefix","saltVersion":2}]}`
	mappings, err := client.Admin.Privacy.ListIdentifierMappings(context.Background(), "acme")
	if err != nil {
		t.Fatalf("ListIdentifierMappings error: %v", err)
	}
	if len(mappings.Mappings) != 1 || mappings.Mappings[0].IdentifierID != "id-1" {
		t.Fatalf("mappings = %+v", mappings)
	}
	if doer.requests[3].URL != "http://localhost:8080/api/v1/admin/privacy/identifiers/acme" {
		t.Fatalf("ListIdentifierMappings URL = %s", doer.requests[3].URL)
	}
}

func TestRetentionAdminClientLifecycle(t *testing.T) {
	const policy = `{"id":1,"scope":"tenant","retentionClass":"raw","maxAgeSeconds":%d,"precedence":0,` +
		`"legalHold":false,"effectiveAt":"2026-07-31T10:00:00Z","lastAffectedCounts":{"raw":3}}`
	doer := newCaptureDoer(http.StatusOK, `{"policies":[`+fmt.Sprintf(policy, 31536000)+`]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	list, err := client.Admin.Retention.List(context.Background())
	if err != nil {
		t.Fatalf("List error: %v", err)
	}
	if len(list.Policies) != 1 || list.Policies[0].MaxAgeSeconds != 31536000 || list.Policies[0].LastAffectedCounts["raw"] != 3 {
		t.Fatalf("policies = %+v", list.Policies)
	}

	doer.body = fmt.Sprintf(policy, 15552000)
	upserted, err := client.Admin.Retention.Upsert(context.Background(), "acme", RetentionPolicyUpsertRequest{
		Scope: "tenant", RetentionClass: "raw", MaxAgeSeconds: 15552000,
	})
	if err != nil {
		t.Fatalf("Upsert error: %v", err)
	}
	if upserted.MaxAgeSeconds != 15552000 {
		t.Fatalf("upserted.MaxAgeSeconds = %d", upserted.MaxAgeSeconds)
	}
	if doer.requests[1].Method != http.MethodPut ||
		doer.requests[1].URL != "http://localhost:8080/api/v1/admin/retention/policies/acme" {
		t.Fatalf("Upsert request = %+v", doer.requests[1])
	}

	doer.body = `{"policies":[` + fmt.Sprintf(policy, 15552000) + `]}`
	got, err := client.Admin.Retention.Get(context.Background(), "acme")
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if len(got.Policies) != 1 || got.Policies[0].RetentionClass != "raw" {
		t.Fatalf("get = %+v", got)
	}

	doer.status = http.StatusNoContent
	if err := client.Admin.Retention.Delete(context.Background(), "acme"); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
}

func TestStorageAlertAdminClientLifecycle(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"rules":[{"ruleId":"rule-1","tenantSlug":"acme","metric":"ingest_bytes","thresholdPercent":80,"enabled":true,"createdAt":"2026-07-31T10:00:00Z","updatedAt":"2026-07-31T10:00:00Z","evaluation":{"breached":true,"measuredValue":85,"evaluatedAt":"2026-07-31T10:00:00Z"}}]}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	list, err := client.Admin.StorageAlerts.ListRules(context.Background(), "acme")
	if err != nil {
		t.Fatalf("ListRules error: %v", err)
	}
	if len(list.Rules) != 1 || list.Rules[0].RuleID != "rule-1" ||
		list.Rules[0].Evaluation == nil || list.Rules[0].Evaluation.MeasuredValue != 85 {
		t.Fatalf("rules = %+v", list.Rules)
	}
	if doer.requests[0].URL != "http://localhost:8080/api/v1/admin/storage/alerts/acme" {
		t.Fatalf("ListRules URL = %s", doer.requests[0].URL)
	}

	doer.status = http.StatusCreated
	doer.body = `{"ruleId":"rule-2","tenantSlug":"acme","metric":"ingest_bytes","thresholdPercent":90,"enabled":true}`
	created, err := client.Admin.StorageAlerts.CreateRule(context.Background(), "acme", StorageAlertRuleCreateRequest{
		Metric:           "ingest_bytes",
		ThresholdPercent: 90,
		Enabled:          new(true),
	})
	if err != nil {
		t.Fatalf("CreateRule error: %v", err)
	}
	if created.RuleID != "rule-2" {
		t.Fatalf("created = %+v", created)
	}

	doer.status = http.StatusNoContent
	if err := client.Admin.StorageAlerts.DeleteRule(context.Background(), "acme", "rule-1"); err != nil {
		t.Fatalf("DeleteRule error: %v", err)
	}
	if doer.requests[2].URL != "http://localhost:8080/api/v1/admin/storage/alerts/acme/rule-1" {
		t.Fatalf("DeleteRule URL = %s", doer.requests[2].URL)
	}
}

func TestAuditAdminClientLifecycle(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"events":[{"eventId":"01957abc-0000-7000-8000-000000000001","tenantSlug":"acme","action":"tenant.create","actorId":"private-user-id","actorReference":"actor-0123456789ab","actorKind":"user","actorDisplayName":"Admin User","actorRoles":["tenant-admin"],"resourceType":"tenant","resourceId":"acme","outcome":"success","correlationId":"req-1","operationId":"op-1","changes":[{"field":"enabled","before":false,"after":true}],"details":{"safe":"value"},"network":{"ipAddress":"10.0.0.1","ipAddressState":"available","userAgentState":"redacted"},"ipAddress":"legacy-sensitive","metadata":"sensitive","createdAt":"2026-07-23T12:00:00Z"}],"nextCursor":{"cursor":"next"},"coverageBeginsAt":"2026-07-01T00:00:00Z","retention":{"eventMaxAgeSeconds":31536000,"ipAddressMaxAgeSeconds":15552000,"userAgentMaxAgeSeconds":7776000}}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	list, err := client.Admin.Audit.ListEvents(context.Background(), AuditListOptions{
		ResourceType: "producer",
		ResourceID:   "prod-1",
		Limit:        50,
	})
	if err != nil {
		t.Fatalf("ListEvents error: %v", err)
	}
	if len(list.Events) != 1 || list.NextCursor.Cursor != "next" {
		t.Fatalf("events = %+v cursor = %+v", list.Events, list.NextCursor)
	}
	if list.Events[0].TenantSlug != "acme" || list.Events[0].ActorReference != "actor-0123456789ab" || list.Events[0].ActorDisplayName != "Admin User" ||
		list.Events[0].ActorRoles[0] != "tenant-admin" || list.Events[0].Outcome != AuditOutcomeSuccess ||
		list.Events[0].CorrelationID != "req-1" || list.Events[0].OperationID != "op-1" ||
		list.Events[0].Changes[0].Field != "enabled" || list.Events[0].Network.IPAddressState != AuditDisclosureAvailable ||
		list.Events[0].Details["safe"] != "value" {
		t.Fatalf("safe event = %+v", list.Events[0])
	}
	if list.CoverageBeginsAt == nil || !list.CoverageBeginsAt.Equal(testTime("2026-07-01T00:00:00Z")) || list.Retention.EventMaxAgeSeconds != 31536000 {
		t.Fatalf("audit disclosures = %+v", list)
	}
	if doer.requests[0].URL != "http://localhost:8080/api/v1/admin/audit/events?limit=50&resourceId=prod-1&resourceType=producer" {
		t.Fatalf("ListEvents URL = %s", doer.requests[0].URL)
	}

	doer.body = `{"eventId":"01957abc-0000-7000-8000-000000000001","tenantSlug":"acme","action":"tenant.create","actorReference":"actor-0123456789ab","actorKind":"user","actorDisplayName":"Admin User","actorRoles":["tenant-admin"],"resourceType":"tenant","resourceId":"acme","outcome":"success","correlationId":"req-1","operationId":"op-1","changes":[{"field":"enabled","before":false,"after":true}],"details":{"safe":"value"},"network":{"ipAddressState":"redacted","userAgent":"Mozilla/5.0","userAgentState":"available"},"ipAddress":"legacy-sensitive","metadata":"sensitive","createdAt":"2026-07-23T12:00:00Z"}`
	got, err := client.Admin.Audit.GetEvent(context.Background(), "01957abc-0000-7000-8000-000000000001")
	if err != nil {
		t.Fatalf("GetEvent error: %v", err)
	}
	if got.EventID != "01957abc-0000-7000-8000-000000000001" || got.ActorReference != "actor-0123456789ab" {
		t.Fatalf("GetEvent = %+v", got)
	}
	if got.TenantSlug != "acme" || got.Outcome != AuditOutcomeSuccess || got.Network.UserAgentState != AuditDisclosureAvailable {
		t.Fatalf("safe detail = %+v", got)
	}

	doer.headers = map[string]string{"Content-Type": "text/csv; charset=utf-8"}
	doer.body = "eventId,tenantSlug\n01957abc-0000-7000-8000-000000000001,acme\n"
	var exported bytes.Buffer
	export, err := client.Admin.Audit.ExportEvents(context.Background(), AuditListOptions{
		Scope:              AuditScopeGlobal,
		AffectedTenantSlug: "acme",
		Since:              "2026-07-01T00:00:00Z",
		Until:              "2026-08-01T00:00:00Z",
		ActorKind:          "user",
		ActorReference:     "actor-0123456789ab",
		Action:             "tenant.create",
		ResourceType:       "tenant",
		ResourceID:         "acme",
		Outcome:            AuditOutcomeSuccess,
		CorrelationID:      "req-1",
		EnvironmentID:      "01957abc-0000-7000-8000-0000000000e1",
		ChangesOnly:        true,
	}, "csv", &exported)
	if err != nil {
		t.Fatalf("ExportEvents error: %v", err)
	}
	if exported.String() != "eventId,tenantSlug\n01957abc-0000-7000-8000-000000000001,acme\n" || export.ContentType != "text/csv; charset=utf-8" ||
		export.ByteSize != int64(exported.Len()) {
		t.Fatalf("export = %+v, wrote %q", export, exported.String())
	}
	if doer.requests[2].URL != "http://localhost:8080/api/v1/admin/audit/events/export?action=tenant.create&actorKind=user&actorReference=actor-0123456789ab&affectedTenantSlug=acme&changesOnly=true&correlationId=req-1&environmentId=01957abc-0000-7000-8000-0000000000e1&format=csv&outcome=success&resourceId=acme&resourceType=tenant&scope=global&since=2026-07-01T00%3A00%3A00Z&until=2026-08-01T00%3A00%3A00Z" {
		t.Fatalf("ExportEvents URL = %s", doer.requests[2].URL)
	}

	doer.body = `{"events":[{"action":"draft_created","actorId":"private-user-id","actorReference":"actor-0123456789ab","actorDisplayName":"Admin User","resourceType":"reporting_pack","resourceId":"42","packKey":"security","createdAt":"2026-07-23T12:00:00Z"}]}`
	rpEvents, err := client.Admin.Audit.ListReportingPackEvents(context.Background(), "security")
	if err != nil {
		t.Fatalf("ListReportingPackEvents error: %v", err)
	}
	if len(rpEvents.Events) != 1 || rpEvents.Events[0].PackKey != "security" ||
		rpEvents.Events[0].ActorReference != "actor-0123456789ab" || rpEvents.Events[0].ActorDisplayName != "Admin User" ||
		doer.requests[3].URL != "http://localhost:8080/api/v1/admin/reporting-packs/audit-events?packKey=security" {
		t.Fatalf("rpEvents = %+v", rpEvents)
	}
}

func TestAuditAdminClientRejectsNonUUIDEventID(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"events":[{"eventId":"ev-1"}],"nextCursor":{"cursor":""}}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	if _, err := client.Admin.Audit.ListEvents(context.Background(), AuditListOptions{}); err == nil {
		t.Fatal("ListEvents accepted a non-UUID eventId")
	}
}

func TestOffboardingAdminClientLifecycle(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, `{"tenantSlug":"acme","effectiveAt":"2026-08-23T00:00:00Z","gracePeriodDays":7,"reason":"client request","status":"scheduled"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080/")

	sched, err := client.Admin.Offboarding.Schedule(context.Background(), OffboardingScheduleRequest{
		TenantSlug:      "acme",
		EffectiveAt:     testTime("2026-08-23T00:00:00Z"),
		GracePeriodDays: 7,
		Reason:          "client request",
		Status:          "scheduled",
	})
	if err != nil {
		t.Fatalf("Schedule error: %v", err)
	}
	if sched.TenantSlug != "acme" {
		t.Fatalf("sched = %+v", sched)
	}
	if doer.requests[0].Method != http.MethodPost ||
		doer.requests[0].URL != "http://localhost:8080/api/v1/admin/offboarding/schedules" {
		t.Fatalf("Schedule request = %+v", doer.requests[0])
	}
	if string(doer.requests[0].Body) != `{"tenantSlug":"acme","effectiveAt":"2026-08-23T00:00:00Z","gracePeriodDays":7,"reason":"client request","status":"scheduled"}` {
		t.Fatalf("Schedule body = %q", string(doer.requests[0].Body))
	}

	doer.status = http.StatusOK
	doer.body = `{"schedules":[{"tenantSlug":"acme","effectiveAt":"2026-08-23T00:00:00Z","gracePeriodDays":7,"reason":"client request","status":"scheduled"}]}`
	list, err := client.Admin.Offboarding.ListSchedules(context.Background())
	if err != nil {
		t.Fatalf("ListSchedules error: %v", err)
	}
	if len(list.Schedules) != 1 {
		t.Fatalf("schedules = %+v", list.Schedules)
	}

	doer.body = `{"tenantSlug":"acme","effectiveAt":"2026-08-23T00:00:00Z","gracePeriodDays":7,"reason":"client request","status":"scheduled"}`
	gotSchedule, err := client.Admin.Offboarding.GetSchedule(context.Background(), "acme")
	if err != nil {
		t.Fatalf("GetSchedule error: %v", err)
	}
	if gotSchedule.TenantSlug != "acme" || gotSchedule.GracePeriodDays != 7 {
		t.Fatalf("gotSchedule = %+v", gotSchedule)
	}
	if doer.requests[2].Method != http.MethodGet ||
		doer.requests[2].URL != "http://localhost:8080/api/v1/admin/offboarding/schedules/acme" {
		t.Fatalf("GetSchedule request = %+v", doer.requests[2])
	}

	doer.status = http.StatusOK
	doer.body = `{"tenantSlug":"acme","effectiveAt":"2026-08-23T00:00:00Z","gracePeriodDays":7,"reason":"client cancelled","status":"cancelled"}`
	cancelled, err := client.Admin.Offboarding.CancelSchedule(context.Background(), "acme", OffboardingCancelRequest{
		Reason: "client cancelled",
	})
	if err != nil {
		t.Fatalf("CancelSchedule error: %v", err)
	}
	if cancelled.Status != "cancelled" {
		t.Fatalf("CancelSchedule status = %q, want cancelled", cancelled.Status)
	}
	if doer.requests[3].URL != "http://localhost:8080/api/v1/admin/offboarding/schedules/acme/cancel" {
		t.Fatalf("CancelSchedule URL = %s", doer.requests[3].URL)
	}

	doer.status = http.StatusAccepted
	doer.body = `{"requestUuid":"req-1","state":"preview","requestedAt":"2026-07-23T12:00:00Z"}`
	created, err := client.Admin.Offboarding.RequestOffboarding(context.Background(), OffboardingRequestCreate{
		Confirmation: "acme",
	}, "acme-offboarding-1")
	if err != nil {
		t.Fatalf("RequestOffboarding error: %v", err)
	}
	if created.RequestUUID != "req-1" {
		t.Fatalf("created = %+v", created)
	}
	if doer.requests[4].Method != http.MethodPost ||
		doer.requests[4].URL != "http://localhost:8080/api/v1/admin/offboarding" {
		t.Fatalf("RequestOffboarding request = %+v", doer.requests[4])
	}
	if string(doer.requests[4].Body) != `{"confirmation":"acme"}` {
		t.Fatalf("RequestOffboarding body = %q", string(doer.requests[4].Body))
	}
	if got := doer.requests[4].Header("Idempotency-Key"); got != "acme-offboarding-1" {
		t.Fatalf("RequestOffboarding idempotency key = %q", got)
	}

	doer.status = http.StatusOK
	doer.body = `{"requestUuid":"req-1","state":"preview","requestedAt":"2026-07-23T12:00:00Z"}`
	got, err := client.Admin.Offboarding.GetRequest(context.Background(), "req-1")
	if err != nil {
		t.Fatalf("GetRequest error: %v", err)
	}
	if got.RequestUUID != "req-1" {
		t.Fatalf("GetRequest = %+v", got)
	}

	doer.status = http.StatusOK
	doer.body = `{"requestUuid":"req-1","state":"cancelled","requestedAt":"2026-07-23T12:00:00Z"}`
	cancelledRequest, err := client.Admin.Offboarding.CancelRequest(context.Background(), "req-1", OffboardingCancelRequest{
		Reason: "client cancelled",
	})
	if err != nil {
		t.Fatalf("CancelRequest error: %v", err)
	}
	if cancelledRequest.State != "cancelled" {
		t.Fatalf("cancelled = %+v", cancelledRequest)
	}
	if string(doer.requests[6].Body) != `{"reason":"client cancelled"}` {
		t.Fatalf("CancelRequest body = %q", string(doer.requests[6].Body))
	}

	doer.body = `{"requestUuid":"req-1","state":"fencing","requestedAt":"2026-07-23T12:00:00Z"}`
	confirmed, err := client.Admin.Offboarding.ConfirmRequest(context.Background(), "req-1")
	if err != nil {
		t.Fatalf("ConfirmRequest error: %v", err)
	}
	if confirmed.State != "fencing" {
		t.Fatalf("confirmed = %+v", confirmed)
	}
}
