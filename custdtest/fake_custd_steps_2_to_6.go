package custdtest

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
)

const (
	jobStatusQueued         = "queued"
	jobStatusCancelled      = "cancelled"
	jobStatusNeedsAttention = "needs_attention"
)

type fakeAPIKeyEntry struct {
	summary custd.KeySummary
	rawKey  string
	revoked bool
}

type fakeWebhookEntry struct {
	webhook       custd.CustomerWebhook
	signingSecret string
}

type fakeCSVImport struct {
	detail custd.ImportDetail
}

type fakeSteps2To6State struct {
	membersByOrg             map[string]map[string]custd.OrgMember
	invitesByOrg             map[string]map[string]custd.OrgInvitation
	apiKeysByOrg             map[string]map[string]*fakeAPIKeyEntry
	apiKeyByRaw              map[string]*fakeAPIKeyEntry
	plans                    map[string]custd.AppPlan
	orgPlans                 map[string]custd.OrgSubscription
	flags                    map[string]custd.FeatureFlag
	inboxBySub               map[string][]*custd.InAppNotification
	prefsBySub               map[string]custd.NotificationPreferences
	webhooksByOrg            map[string]map[string]*fakeWebhookEntry
	deliveriesByID           map[string]*custd.WebhookDelivery
	jobs                     map[string]*custd.DurableJob
	searchDocsByOrg          map[string]map[string]custd.Document
	importsByOrg             map[string]map[string]*fakeCSVImport
	pdfTemplates             []custd.TemplateRecord
	jobSecret                string
	previousJobSecret        string
	previousJobSecretExpires *time.Time
}

func newFakeSteps2To6State() *fakeSteps2To6State {
	return &fakeSteps2To6State{
		membersByOrg:    make(map[string]map[string]custd.OrgMember),
		invitesByOrg:    make(map[string]map[string]custd.OrgInvitation),
		apiKeysByOrg:    make(map[string]map[string]*fakeAPIKeyEntry),
		apiKeyByRaw:     make(map[string]*fakeAPIKeyEntry),
		plans:           make(map[string]custd.AppPlan),
		orgPlans:        make(map[string]custd.OrgSubscription),
		flags:           make(map[string]custd.FeatureFlag),
		inboxBySub:      make(map[string][]*custd.InAppNotification),
		prefsBySub:      make(map[string]custd.NotificationPreferences),
		webhooksByOrg:   make(map[string]map[string]*fakeWebhookEntry),
		deliveriesByID:  make(map[string]*custd.WebhookDelivery),
		jobs:            make(map[string]*custd.DurableJob),
		searchDocsByOrg: make(map[string]map[string]custd.Document),
		importsByOrg:    make(map[string]map[string]*fakeCSVImport),
		jobSecret:       "jobsec_fake",
	}
}

// AddOrgMember seeds an organisation member in FakeCustd for team tests.
func (f *FakeCustd) AddOrgMember(orgID string, member custd.OrgMember) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.s26.membersByOrg[orgID] == nil {
		f.s26.membersByOrg[orgID] = make(map[string]custd.OrgMember)
	}
	if member.JoinedAt.IsZero() {
		member.JoinedAt = f.now().UTC()
	}
	f.s26.membersByOrg[orgID][member.MembershipID] = member
}

func (f *FakeCustd) handleAdminEnvironmentSteps2To5(w http.ResponseWriter, r *http.Request, body []byte) {
	rel := strings.TrimPrefix(r.URL.Path, "/api/v1/admin/environments/")
	parts := splitPath(rel)
	if len(parts) < 2 {
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
		return
	}
	envID := parts[0]
	switch {
	case len(parts) == 3 && parts[1] == "api-keys" && parts[2] == "verify" && r.Method == http.MethodPost:
		f.handleVerifyAPIKey(w, body)
	case len(parts) == 2 && parts[1] == "plans" && r.Method == http.MethodGet:
		f.handleListPlans(w, envID)
	case len(parts) == 3 && parts[1] == "plans" && r.Method == http.MethodPut:
		f.handleUpsertPlan(w, envID, parts[2], body)
	case len(parts) == 3 && parts[1] == "plans" && r.Method == http.MethodDelete:
		f.handleDeletePlan(w, parts[2])
	case len(parts) == 2 && parts[1] == "feature-flags" && r.Method == http.MethodGet:
		f.handleListFeatureFlags(w, envID)
	case len(parts) == 3 && parts[1] == "feature-flags" && r.Method == http.MethodPut:
		f.handleUpsertFeatureFlag(w, envID, parts[2], body)
	case len(parts) == 3 && parts[1] == "feature-flags" && r.Method == http.MethodDelete:
		f.mu.Lock()
		delete(f.s26.flags, parts[2])
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case len(parts) == 4 && parts[1] == "principals" && parts[3] == "organisations" && r.Method == http.MethodGet:
		f.handleListPrincipalOrgs(w, envID, parts[2])
	case len(parts) >= 4 && parts[1] == "organisations":
		f.handleAdminOrgSteps2To5(w, r, envID, parts[2], parts[3:], body)
	default:
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
	}
}

func (f *FakeCustd) handleDeletePlan(w http.ResponseWriter, planKey string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, subscription := range f.s26.orgPlans {
		if subscription.PlanKey == planKey {
			writeProblem(w, http.StatusConflict, "plan_in_use", "an organisation is on this plan", http.MethodDelete, planKey)
			return
		}
	}
	delete(f.s26.plans, planKey)
	w.WriteHeader(http.StatusNoContent)
}

type fakeOrgWriteRequest struct {
	ActorSubject string   `json:"actorSubject"`
	Role         string   `json:"role"`
	Roles        []string `json:"roles"`
	Scopes       []string `json:"scopes"`
}

// refusedActor says why Custd would refuse who is acting. A server must name the person acting on
// members, invitations and keys. Team writes enforce active membership, team-management authority,
// and non-administrator privilege-escalation bounds; API keys stay bounded by member permissions.
func (f *FakeCustd) refusedActor(r *http.Request, orgID string, sub []string, body []byte) string {
	if r.Method == http.MethodGet || !slices.Contains([]string{"members", "invitations", "api-keys"}, sub[0]) {
		return ""
	}
	var req fakeOrgWriteRequest
	_ = json.Unmarshal(body, &req)
	subject := strings.TrimSpace(cmp.Or(req.ActorSubject, r.URL.Query().Get("actorSubject")))
	if subject == "" {
		return "actorSubject is required"
	}
	if sub[0] == "api-keys" {
		if f.exceedsMember(orgID, subject, req.Scopes) {
			return "a key cannot do more than the person creating it"
		}
		return ""
	}
	return f.refusedTeamWrite(r.Method, orgID, sub, subject, &req)
}

func (f *FakeCustd) refusedTeamWrite(method, orgID string, sub []string, subject string, req *fakeOrgWriteRequest) string {
	if !isTeamWriteRoute(method, sub) {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	actor, ok := f.findOrgMemberLocked(orgID, subject)
	if !ok {
		return "actor is not an active member of organisation"
	}
	if !canManageTeam(actor) {
		return "actor may not manage team"
	}
	if isTeamAdministrator(actor) {
		return ""
	}
	actorRank := highestBuiltInRoleRank(actor.Role, actor.Roles)
	return f.refusedTeamPrivilegeEscalationLocked(method, orgID, sub, actorRank, req)
}

func isTeamWriteRoute(method string, sub []string) bool {
	switch {
	case len(sub) == 1 && sub[0] == "invitations" && method == http.MethodPost:
		return true
	case len(sub) == 2 && sub[0] == "invitations" && method == http.MethodDelete:
		return true
	case len(sub) == 3 && sub[0] == "members" && sub[2] == "roles" && method == http.MethodPut:
		return true
	case len(sub) == 2 && sub[0] == "members" && method == http.MethodDelete:
		return true
	default:
		return false
	}
}

func (f *FakeCustd) findOrgMemberLocked(orgID, subject string) (custd.OrgMember, bool) {
	for _, member := range f.s26.membersByOrg[orgID] {
		if member.Subject == subject {
			return member, true
		}
	}
	return custd.OrgMember{}, false
}

func builtInRoleRank(role string) int {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "viewer":
		return 1
	case "member":
		return 2
	case "administrator":
		return 3
	default:
		return 0
	}
}

func highestBuiltInRoleRank(primary string, roles []string) int {
	best := builtInRoleRank(primary)
	for _, role := range roles {
		if rank := builtInRoleRank(role); rank > best {
			best = rank
		}
	}
	return best
}

func isTeamAdministrator(member custd.OrgMember) bool {
	return highestBuiltInRoleRank(member.Role, member.Roles) >= builtInRoleRank("administrator")
}

func canManageTeam(member custd.OrgMember) bool {
	if isTeamAdministrator(member) {
		return true
	}
	for _, perm := range member.Permissions {
		switch strings.TrimSpace(perm) {
		case "team.manage", "*":
			return true
		}
	}
	return false
}

func effectiveInviteRoles(role string, roles []string) (string, []string) {
	resolvedRoles := roles
	if len(resolvedRoles) == 0 && role != "" {
		resolvedRoles = []string{role}
	}
	resolvedRole := role
	if resolvedRole == "" && len(resolvedRoles) > 0 {
		resolvedRole = resolvedRoles[0]
	}
	if resolvedRole == "" {
		resolvedRole = "member"
		resolvedRoles = []string{resolvedRole}
	}
	return resolvedRole, resolvedRoles
}

func (f *FakeCustd) refusedTeamPrivilegeEscalationLocked(
	method, orgID string, sub []string, actorRank int, req *fakeOrgWriteRequest,
) string {
	switch {
	case len(sub) == 1 && sub[0] == "invitations" && method == http.MethodPost:
		role, roles := effectiveInviteRoles(req.Role, req.Roles)
		if highestBuiltInRoleRank(role, roles) > actorRank {
			return "cannot grant a role above actor authority"
		}
	case len(sub) == 2 && sub[0] == "invitations" && method == http.MethodDelete:
		if inv, ok := f.s26.invitesByOrg[orgID][sub[1]]; ok && highestBuiltInRoleRank(inv.Role, inv.Roles) > actorRank {
			return "cannot revoke an invitation above actor authority"
		}
	case len(sub) == 3 && sub[0] == "members" && sub[2] == "roles" && method == http.MethodPut:
		if target, ok := f.s26.membersByOrg[orgID][sub[1]]; ok && highestBuiltInRoleRank(target.Role, target.Roles) > actorRank {
			return "cannot modify a member above actor authority"
		}
		if highestBuiltInRoleRank(req.Role, req.Roles) > actorRank {
			return "cannot grant a role above actor authority"
		}
	case len(sub) == 2 && sub[0] == "members" && method == http.MethodDelete:
		if target, ok := f.s26.membersByOrg[orgID][sub[1]]; ok && highestBuiltInRoleRank(target.Role, target.Roles) > actorRank {
			return "cannot remove a member above actor authority"
		}
	}
	return ""
}

func (f *FakeCustd) exceedsMember(orgID, subject string, scopes []string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, member := range f.s26.membersByOrg[orgID] {
		if member.Subject == subject {
			held := member.Permissions
			return !slices.Contains(held, "*") &&
				slices.ContainsFunc(scopes, func(scope string) bool { return !slices.Contains(held, scope) })
		}
	}
	return false
}

func (f *FakeCustd) handleAdminOrgSteps2To5(w http.ResponseWriter, r *http.Request, envID, orgID string, sub []string, body []byte) {
	if refusal := f.refusedActor(r, orgID, sub, body); refusal != "" {
		writeProblem(w, http.StatusForbidden, "privilege_escalation_refused", refusal, r.Method, r.URL.Path)
		return
	}
	switch {
	case len(sub) == 1 && sub[0] == "members" && r.Method == http.MethodGet:
		f.handleListOrgMembers(w, envID, orgID)
	case len(sub) == 2 && sub[0] == "members" && r.Method == http.MethodDelete:
		f.mu.Lock()
		delete(f.s26.membersByOrg[orgID], sub[1])
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case len(sub) == 3 && sub[0] == "members" && sub[2] == "roles" && r.Method == http.MethodPut:
		f.handleUpdateMemberRoles(w, orgID, sub[1], body)
	case len(sub) == 1 && sub[0] == "invitations" && r.Method == http.MethodPost:
		f.handleCreateOrgInvite(w, orgID, body)
	case len(sub) == 2 && sub[0] == "invitations" && r.Method == http.MethodDelete:
		f.mu.Lock()
		delete(f.s26.invitesByOrg[orgID], sub[1])
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case len(sub) == 1 && sub[0] == "api-keys" && r.Method == http.MethodPost:
		f.handleCreateAPIKey(w, envID, orgID, body)
	case len(sub) == 1 && sub[0] == "api-keys" && r.Method == http.MethodGet:
		f.handleListAPIKeys(w, envID, orgID)
	case len(sub) == 2 && sub[0] == "api-keys" && r.Method == http.MethodDelete:
		f.handleRevokeAPIKey(w, orgID, sub[1])
	case len(sub) == 1 && sub[0] == "audit-events" && r.Method == http.MethodGet:
		f.handleListOrgAuditEvents(w, r, envID, orgID)
	case len(sub) == 1 && sub[0] == "plan" && r.Method == http.MethodGet:
		f.handleGetOrgPlan(w, envID, orgID)
	case len(sub) == 1 && sub[0] == "plan" && r.Method == http.MethodPut:
		f.handleUpsertOrgPlan(w, envID, orgID, body)
	case len(sub) == 2 && sub[0] == "entitlements" && sub[1] == "check" && r.Method == http.MethodPost:
		f.handleCheckEntitlement(w, orgID, body)
	case len(sub) == 1 && sub[0] == "feature-flags" && r.Method == http.MethodGet:
		f.handleListOrgFeatureFlags(w, envID, orgID)
	default:
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
	}
}

func (f *FakeCustd) handleListOrgMembers(w http.ResponseWriter, envID, orgID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	members := make([]custd.OrgMember, 0, len(f.s26.membersByOrg[orgID]))
	for _, m := range f.s26.membersByOrg[orgID] {
		members = append(members, m)
	}
	invites := make([]custd.OrgInvitation, 0, len(f.s26.invitesByOrg[orgID]))
	for _, inv := range f.s26.invitesByOrg[orgID] {
		invites = append(invites, inv)
	}
	writeJSON(w, http.StatusOK, custd.OrgMemberListResponse{
		EnvironmentID:  envID,
		OrganisationID: orgID,
		Members:        members,
		Invitations:    invites,
	})
}

func (f *FakeCustd) handleUpdateMemberRoles(w http.ResponseWriter, orgID, membershipID string, body []byte) {
	var req custd.OrgMemberRolesUpdateRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	roles := req.Roles
	if len(roles) == 0 && req.Role != "" {
		roles = []string{req.Role}
	}
	role := req.Role
	if role == "" && len(roles) > 0 {
		role = roles[0]
	}
	if m, ok := f.s26.membersByOrg[orgID][membershipID]; ok {
		m.Role = role
		m.Roles = roles
		f.s26.membersByOrg[orgID][membershipID] = m
	}
	writeJSON(w, http.StatusOK, custd.OrgMemberRolesResponse{
		MembershipID:   membershipID,
		OrganisationID: orgID,
		Role:           role,
		Roles:          roles,
		Permissions:    []string{},
	})
}

func (f *FakeCustd) handleCreateOrgInvite(w http.ResponseWriter, orgID string, body []byte) {
	var req custd.OrgInvitationCreateRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	exp := now.Add(72 * time.Hour)
	id := f.nextUUIDLocked("01950000-0000-7000-8500")
	role, roles := effectiveInviteRoles(req.Role, req.Roles)
	inv := custd.OrgInvitation{
		InvitationID: id,
		Email:        req.Email,
		Role:         role,
		Roles:        roles,
		State:        "pending",
		ExpiresAt:    exp,
		CreatedAt:    now,
	}
	if f.s26.invitesByOrg[orgID] == nil {
		f.s26.invitesByOrg[orgID] = make(map[string]custd.OrgInvitation)
	}
	f.s26.invitesByOrg[orgID][id] = inv
	writeJSON(w, http.StatusCreated, custd.OrgInvitationCreated{
		Invitation:  inv,
		InviteToken: "fake-invite-token-" + id,
		ExpiresAt:   exp,
	})
}

func (f *FakeCustd) handleListPrincipalOrgs(w http.ResponseWriter, envID, subject string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	orgs := make([]custd.PrincipalOrganisation, 0)
	for orgID, members := range f.s26.membersByOrg {
		for _, m := range members {
			if m.Subject == subject {
				orgs = append(orgs, custd.PrincipalOrganisation{
					OrganisationID: orgID,
					Slug:           orgID,
					Name:           orgID,
					Role:           m.Role,
					Roles:          m.Roles,
					Permissions:    m.Permissions,
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, custd.PrincipalOrganisationsResponse{
		EnvironmentID: envID,
		Subject:       subject,
		Organisations: orgs,
	})
}

func (f *FakeCustd) handleCreateAPIKey(w http.ResponseWriter, envID, orgID string, body []byte) {
	var req custd.CreateKeyRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	id := f.nextUUIDLocked("01950000-0000-7000-8600")
	raw := fmt.Sprintf("ck_test_%016d", f.seq)
	summary := custd.KeySummary{
		ID:             id,
		EnvironmentID:  envID,
		OrganisationID: orgID,
		Name:           req.Name,
		KeyPrefix:      raw[:12],
		Scopes:         slices.Clone(req.Scopes),
		CreatedBy:      req.ActorSubject,
		ExpiresAt:      req.ExpiresAt,
		CreatedAt:      now,
	}
	entry := &fakeAPIKeyEntry{summary: summary, rawKey: raw}
	if f.s26.apiKeysByOrg[orgID] == nil {
		f.s26.apiKeysByOrg[orgID] = make(map[string]*fakeAPIKeyEntry)
	}
	f.s26.apiKeysByOrg[orgID][id] = entry
	f.s26.apiKeyByRaw[raw] = entry
	writeJSON(w, http.StatusCreated, custd.CreatedKeyResponse{Key: summary, RawKey: raw})
}

func (f *FakeCustd) handleListAPIKeys(w http.ResponseWriter, envID, orgID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := make([]custd.KeySummary, 0, len(f.s26.apiKeysByOrg[orgID]))
	for _, entry := range f.s26.apiKeysByOrg[orgID] {
		keys = append(keys, entry.summary)
	}
	writeJSON(w, http.StatusOK, custd.KeyListResponse{
		EnvironmentID:  envID,
		OrganisationID: orgID,
		Keys:           keys,
	})
}

func (f *FakeCustd) handleRevokeAPIKey(w http.ResponseWriter, orgID, keyID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if entry, ok := f.s26.apiKeysByOrg[orgID][keyID]; ok {
		now := f.now().UTC()
		entry.revoked = true
		entry.summary.RevokedAt = &now
	}
	w.WriteHeader(http.StatusNoContent)
}

func (f *FakeCustd) handleVerifyAPIKey(w http.ResponseWriter, body []byte) {
	var req custd.VerifyKeyRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	entry, ok := f.s26.apiKeyByRaw[req.Key]
	if !ok {
		writeJSON(w, http.StatusOK, custd.VerifyKeyResponse{Valid: false, Reason: "not_found"})
		return
	}
	if entry.revoked {
		writeJSON(w, http.StatusOK, custd.VerifyKeyResponse{Valid: false, Reason: "revoked"})
		return
	}
	writeJSON(w, http.StatusOK, custd.VerifyKeyResponse{
		Valid:          true,
		Reason:         "ok",
		KeyID:          entry.summary.ID,
		EnvironmentID:  entry.summary.EnvironmentID,
		OrganisationID: entry.summary.OrganisationID,
		Name:           entry.summary.Name,
		Scopes:         entry.summary.Scopes,
		ExpiresAt:      entry.summary.ExpiresAt,
	})
}

func (f *FakeCustd) handleListOrgAuditEvents(w http.ResponseWriter, r *http.Request, envID, orgID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	actionFilter := r.URL.Query().Get("action")
	events := make([]custd.OrgAuditEvent, 0)
	for _, rec := range f.auditEvents {
		if actionFilter != "" && rec.Event.Action != actionFilter {
			continue
		}
		events = append(events, custd.OrgAuditEvent{
			EventID:      rec.Event.EventID,
			ActorSubject: rec.Event.ActorSubject,
			Action:       rec.Event.Action,
			ResourceType: rec.Event.ResourceType,
			ResourceID:   rec.Event.ResourceID,
			Outcome:      string(rec.Event.Outcome),
			CreatedAt:    f.now().UTC(),
		})
	}
	writeJSON(w, http.StatusOK, custd.OrgAuditListResponse{
		EnvironmentID:  envID,
		OrganisationID: orgID,
		Events:         events,
	})
}

func (f *FakeCustd) handleListPlans(w http.ResponseWriter, envID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	plans := make([]custd.AppPlan, 0, len(f.s26.plans))
	for _, p := range f.s26.plans {
		plans = append(plans, p)
	}
	writeJSON(w, http.StatusOK, custd.AppPlanListResponse{EnvironmentID: envID, Plans: plans})
}

func (f *FakeCustd) handleUpsertPlan(w http.ResponseWriter, envID, planKey string, body []byte) {
	var req custd.UpsertPlanRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	p := custd.AppPlan{
		ID:                  f.nextUUIDLocked("01950000-0000-7000-8700"),
		EnvironmentID:       envID,
		PlanKey:             planKey,
		Name:                req.Name,
		Features:            slices.Clone(req.Features),
		Limits:              req.Limits,
		TrialDays:           derefInt64(req.TrialDays),
		MonthlyPriceCents:   derefInt64(req.MonthlyPriceCents),
		Currency:            req.Currency,
		GracePeriodDays:     derefInt64(req.GracePeriodDays),
		FailedPaymentAction: string(req.FailedPaymentAction),
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if p.Limits == nil {
		p.Limits = map[string]int64{}
	}
	f.s26.plans[planKey] = p
	writeJSON(w, http.StatusOK, p)
}

func (f *FakeCustd) handleGetOrgPlan(w http.ResponseWriter, envID, orgID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sub, ok := f.s26.orgPlans[orgID]
	if !ok {
		now := f.now().UTC()
		sub = custd.OrgSubscription{
			ID:             f.nextUUIDLocked("01950000-0000-7000-8750"),
			EnvironmentID:  envID,
			OrganisationID: orgID,
			PlanKey:        "free",
			Status:         "active",
			CreatedAt:      now,
			UpdatedAt:      now,
		}
	}
	var planPtr *custd.AppPlan
	if p, found := f.s26.plans[sub.PlanKey]; found {
		cp := p
		planPtr = &cp
	}
	writeJSON(w, http.StatusOK, custd.OrgPlanView{Subscription: sub, Plan: planPtr})
}

func (f *FakeCustd) handleUpsertOrgPlan(w http.ResponseWriter, envID, orgID string, body []byte) {
	var req custd.UpsertOrgPlanRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	status := string(req.Status)
	if status == "" {
		status = "active"
	}
	sub := custd.OrgSubscription{
		ID:               f.nextUUIDLocked("01950000-0000-7000-8750"),
		EnvironmentID:    envID,
		OrganisationID:   orgID,
		PlanKey:          req.PlanKey,
		Status:           status,
		TrialEndsAt:      req.TrialEndsAt,
		CurrentPeriodEnd: req.CurrentPeriodEnd,
		GraceEndsAt:      req.GraceEndsAt,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	f.s26.orgPlans[orgID] = sub
	var planPtr *custd.AppPlan
	if p, found := f.s26.plans[sub.PlanKey]; found {
		cp := p
		planPtr = &cp
	}
	writeJSON(w, http.StatusOK, custd.OrgPlanView{Subscription: sub, Plan: planPtr})
}

func (f *FakeCustd) handleCheckEntitlement(w http.ResponseWriter, orgID string, body []byte) {
	var req custd.EntitlementCheckRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	sub, hasSub := f.s26.orgPlans[orgID]
	planKey := "free"
	status := "active"
	if hasSub {
		planKey = sub.PlanKey
		status = sub.Status
	}
	plan, hasPlan := f.s26.plans[planKey]
	allowed := true
	reason := "allowed"
	var limitPtr, remPtr *int64
	if req.Feature != "" && hasPlan {
		if !slices.Contains(plan.Features, req.Feature) {
			allowed = false
			reason = "feature_not_in_plan"
		}
	}
	if req.LimitKey != "" && hasPlan {
		if lim, ok := plan.Limits[req.LimitKey]; ok {
			l := lim
			limitPtr = &l
			rem := lim - derefInt64(req.CurrentUsage)
			if rem < 0 {
				rem = 0
			}
			remPtr = &rem
			if derefInt64(req.CurrentUsage) >= lim {
				allowed = false
				reason = "limit_exceeded"
			}
		}
	}
	writeJSON(w, http.StatusOK, custd.EntitlementCheckResponse{
		Allowed:         allowed,
		Reason:          reason,
		PlanKey:         planKey,
		Status:          status,
		CacheTTLSeconds: 60,
		Limit:           limitPtr,
		Remaining:       remPtr,
	})
}

func (f *FakeCustd) handleListFeatureFlags(w http.ResponseWriter, envID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	flags := make([]custd.FeatureFlag, 0, len(f.s26.flags))
	for _, fl := range f.s26.flags {
		flags = append(flags, fl)
	}
	writeJSON(w, http.StatusOK, custd.FeatureFlagListResponse{EnvironmentID: envID, Flags: flags})
}

func (f *FakeCustd) handleUpsertFeatureFlag(w http.ResponseWriter, envID, flagKey string, body []byte) {
	var req custd.UpsertFeatureFlagRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	overrides := req.OrgOverrides
	if overrides == nil {
		overrides = map[string]bool{}
	}
	fl := custd.FeatureFlag{
		ID:             f.nextUUIDLocked("01950000-0000-7000-8800"),
		EnvironmentID:  envID,
		FlagKey:        flagKey,
		Description:    req.Description,
		DefaultEnabled: derefBool(req.DefaultEnabled),
		OrgOverrides:   overrides,
		RolloutPercent: derefInt64(req.RolloutPercent),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	f.s26.flags[flagKey] = fl
	writeJSON(w, http.StatusOK, fl)
}

func (f *FakeCustd) handleListOrgFeatureFlags(w http.ResponseWriter, envID, orgID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	evaluated := make([]custd.EvaluatedFeatureFlag, 0, len(f.s26.flags))
	for _, fl := range f.s26.flags {
		enabled := fl.DefaultEnabled
		source := "default"
		if ov, ok := fl.OrgOverrides[orgID]; ok {
			enabled = ov
			source = "org_override"
		}
		evaluated = append(evaluated, custd.EvaluatedFeatureFlag{
			FlagKey:     fl.FlagKey,
			Enabled:     enabled,
			Source:      source,
			Description: fl.Description,
		})
	}
	writeJSON(w, http.StatusOK, custd.OrgFeatureFlagsResponse{
		EnvironmentID:  envID,
		OrganisationID: orgID,
		Flags:          evaluated,
	})
}

func (f *FakeCustd) handleNotificationsSteps3To4(w http.ResponseWriter, r *http.Request, envID string, parts []string, body []byte) {
	switch {
	case len(parts) == 2 && parts[1] == "notify" && r.Method == http.MethodPost:
		f.handleNotifyRecipient(w, envID, body)
	case len(parts) == 3 && parts[1] == "inbox" && r.Method == http.MethodGet:
		f.handleListInbox(w, r, parts[2])
	case len(parts) == 4 && parts[1] == "inbox" && parts[3] == "read-all" && r.Method == http.MethodPost:
		f.handleMarkAllInboxRead(w, parts[2])
	case len(parts) == 5 && parts[1] == "inbox" && parts[4] == "read" && r.Method == http.MethodPost:
		f.handleMarkInboxRead(w, parts[2], parts[3])
	case len(parts) == 3 && parts[1] == "preferences" && r.Method == http.MethodGet:
		f.handleGetPreferences(w, envID, parts[2])
	case len(parts) == 3 && parts[1] == "preferences" && r.Method == http.MethodPut:
		f.handleUpdatePreferences(w, envID, parts[2], body)
	case len(parts) == 2 && parts[1] == "jobs" && r.Method == http.MethodPost:
		f.handleEnqueueJob(w, envID, body)
	case len(parts) == 2 && parts[1] == "jobs" && r.Method == http.MethodGet:
		f.handleListJobs(w)
	case len(parts) == 3 && parts[1] == "jobs" && parts[2] == "signing-secret" && r.Method == http.MethodGet:
		f.handleGetJobSigningSecret(w)
	case len(parts) == 4 && parts[1] == "jobs" && parts[2] == "signing-secret" && parts[3] == "rotate" && r.Method == http.MethodPost:
		f.handleRotateJobSigningSecret(w, body)
	case len(parts) == 3 && parts[1] == "jobs" && r.Method == http.MethodGet:
		f.handleGetJob(w, parts[2])
	case len(parts) == 4 && parts[1] == "jobs" && parts[3] == "cancel" && r.Method == http.MethodPost:
		f.handleCancelJob(w, parts[2])
	case len(parts) == 4 && parts[1] == "jobs" && parts[3] == "retry" && r.Method == http.MethodPost:
		f.handleRetryJob(w, parts[2])
	case len(parts) >= 4 && parts[1] == "organisations" && parts[3] == "webhooks":
		f.handleCustomerWebhooks(w, r, envID, parts[2], parts[4:], body)
	default:
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
	}
}

func (f *FakeCustd) handleNotifyRecipient(w http.ResponseWriter, envID string, body []byte) {
	var req custd.NotifyRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	channels := fakeCandidateChannels(req.PreferredChannels)
	prefs, hasPrefs := f.s26.prefsBySub[req.RecipientSubject]
	var prefsPtr *custd.NotificationPreferences
	if hasPrefs {
		prefsPtr = &prefs
	}
	inQuiet, quietEnd := fakeQuietHoursWindow(prefsPtr, now)
	if inQuiet && !derefBool(req.Urgent) && fakeHasExternalChannel(channels) {
		writeJSON(w, http.StatusOK, f.deferFakeNotifyQuietHoursLocked(envID, req, prefsPtr, channels, now, quietEnd))
		return
	}
	writeJSON(w, http.StatusOK, f.dispatchFakeNotifyImmediateLocked(envID, req, prefsPtr, channels, now))
}

func (f *FakeCustd) deferFakeNotifyQuietHoursLocked(
	envID string,
	req custd.NotifyRequest,
	prefs *custd.NotificationPreferences,
	channels []string,
	now, quietEnd time.Time,
) custd.NotifyResult {
	attempts := make([]custd.NotifyAttempt, 0, len(channels))
	var chosenChannel, notificationID string
	externalScheduled := false
	inAppDelivered := false

	for _, ch := range channels {
		if !fakeChannelEnabled(prefs, ch) {
			attempts = append(attempts, custd.NotifyAttempt{Channel: ch, Outcome: "skipped", Reason: "disabled_by_preference"})
			continue
		}
		if ch == "in_app" {
			itemID := f.insertFakeInAppLocked(envID, req, now)
			inAppDelivered = true
			notificationID = itemID
			if chosenChannel == "" {
				chosenChannel = "in_app"
			}
			attempts = append(attempts, custd.NotifyAttempt{Channel: "in_app", Outcome: "delivered", DeliveryID: itemID})
			continue
		}
		if ch == "email" || ch == "sms" {
			if externalScheduled {
				continue
			}
			if reason := fakeExternalPrereqFailure(req, ch); reason != "" {
				attempts = append(attempts, custd.NotifyAttempt{Channel: ch, Outcome: "skipped", Reason: reason})
				continue
			}
			deliveryID := f.nextUUIDLocked("01950000-0000-7000-8900")
			externalScheduled = true
			if chosenChannel == "" {
				chosenChannel = ch
			}
			if notificationID == "" {
				notificationID = deliveryID
			}
			attempts = append(attempts, custd.NotifyAttempt{
				Channel:    ch,
				Outcome:    "deferred_quiet_hours",
				Reason:     "quiet_hours",
				DeliveryID: deliveryID,
			})
			continue
		}
		attempts = append(attempts, custd.NotifyAttempt{Channel: ch, Outcome: "skipped", Reason: "unsupported_channel"})
	}

	if externalScheduled {
		ts := quietEnd
		return custd.NotifyResult{
			Status:         "deferred_quiet_hours",
			ChosenChannel:  chosenChannel,
			NotificationID: notificationID,
			DelayedUntil:   &ts,
			Attempts:       attempts,
		}
	}
	if inAppDelivered {
		return custd.NotifyResult{
			Status:         "delivered",
			ChosenChannel:  "in_app",
			NotificationID: notificationID,
			Attempts:       attempts,
		}
	}
	return custd.NotifyResult{
		Status:         "failed",
		ChosenChannel:  "",
		NotificationID: "",
		Attempts:       attempts,
	}
}

func (f *FakeCustd) dispatchFakeNotifyImmediateLocked(
	envID string,
	req custd.NotifyRequest,
	prefs *custd.NotificationPreferences,
	channels []string,
	now time.Time,
) custd.NotifyResult {
	attempts := make([]custd.NotifyAttempt, 0, len(channels))
	for _, ch := range channels {
		if !fakeChannelEnabled(prefs, ch) {
			attempts = append(attempts, custd.NotifyAttempt{Channel: ch, Outcome: "skipped", Reason: "disabled_by_preference"})
			continue
		}
		if ch == "in_app" {
			itemID := f.insertFakeInAppLocked(envID, req, now)
			attempts = append(attempts, custd.NotifyAttempt{Channel: "in_app", Outcome: "delivered", DeliveryID: itemID})
			return custd.NotifyResult{
				Status:         "delivered",
				ChosenChannel:  "in_app",
				NotificationID: itemID,
				Attempts:       attempts,
			}
		}
		if ch == "email" || ch == "sms" {
			if reason := fakeExternalPrereqFailure(req, ch); reason != "" {
				attempts = append(attempts, custd.NotifyAttempt{Channel: ch, Outcome: "skipped", Reason: reason})
				continue
			}
			deliveryID := f.nextUUIDLocked("01950000-0000-7000-8900")
			attempts = append(attempts, custd.NotifyAttempt{Channel: ch, Outcome: "queued", DeliveryID: deliveryID})
			return custd.NotifyResult{
				Status:         "queued",
				ChosenChannel:  ch,
				NotificationID: deliveryID,
				Attempts:       attempts,
			}
		}
		attempts = append(attempts, custd.NotifyAttempt{Channel: ch, Outcome: "skipped", Reason: "unsupported_channel"})
	}
	return custd.NotifyResult{
		Status:         "failed",
		ChosenChannel:  "",
		NotificationID: "",
		Attempts:       attempts,
	}
}

func (f *FakeCustd) insertFakeInAppLocked(envID string, req custd.NotifyRequest, now time.Time) string {
	id := f.nextUUIDLocked("01950000-0000-7000-8900")
	item := &custd.InAppNotification{
		ID:               id,
		EnvironmentID:    envID,
		OrganisationID:   req.OrganisationID,
		RecipientSubject: req.RecipientSubject,
		EventKey:         req.EventKey,
		Title:            req.Title,
		Body:             req.Body,
		ActionURL:        req.ActionURL,
		Urgent:           derefBool(req.Urgent),
		CreatedAt:        now,
	}
	f.s26.inboxBySub[req.RecipientSubject] = append(f.s26.inboxBySub[req.RecipientSubject], item)
	return id
}

func fakeCandidateChannels(preferred []string) []string {
	out := make([]string, 0, len(preferred))
	for _, raw := range preferred {
		ch := strings.TrimSpace(raw)
		if ch != "" && !slices.Contains(out, ch) {
			out = append(out, ch)
		}
	}
	if len(out) == 0 {
		return []string{"in_app", "email", "sms"}
	}
	return out
}

func fakeHasExternalChannel(channels []string) bool {
	return slices.Contains(channels, "email") || slices.Contains(channels, "sms")
}

func fakeChannelEnabled(prefs *custd.NotificationPreferences, ch string) bool {
	if prefs == nil || prefs.ChannelPrefs == nil {
		return ch != "push"
	}
	enabled, ok := prefs.ChannelPrefs[ch]
	if !ok {
		return ch != "push"
	}
	return enabled
}

func fakeExternalPrereqFailure(req custd.NotifyRequest, ch string) string {
	switch ch {
	case "email":
		if strings.TrimSpace(req.RecipientEmail) == "" {
			return "missing_recipient_email"
		}
		if strings.TrimSpace(req.TemplateKey) == "" && strings.TrimSpace(req.Body) == "" {
			return "missing_template"
		}
		return ""
	case "sms":
		if strings.TrimSpace(req.RecipientPhone) == "" {
			return "missing_recipient_phone"
		}
		if strings.TrimSpace(req.TemplateKey) == "" && strings.TrimSpace(req.Body) == "" {
			return "missing_template"
		}
		return ""
	default:
		return "unsupported_channel"
	}
}

func fakeQuietHoursWindow(prefs *custd.NotificationPreferences, now time.Time) (bool, time.Time) {
	if prefs == nil || !prefs.QuietHoursEnabled {
		return false, time.Time{}
	}
	startRaw := strings.TrimSpace(prefs.QuietHoursStart)
	endRaw := strings.TrimSpace(prefs.QuietHoursEnd)
	if startRaw == "" || endRaw == "" {
		return true, now.Add(8 * time.Hour)
	}
	sh, sm, okS := fakeParseClock(startRaw)
	eh, em, okE := fakeParseClock(endRaw)
	if !okS || !okE {
		return false, time.Time{}
	}
	startMins, endMins := sh*60+sm, eh*60+em
	if startMins == endMins {
		return false, time.Time{}
	}
	tz := strings.TrimSpace(prefs.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	localNow := now.In(loc)
	nowMins := localNow.Hour()*60 + localNow.Minute()
	if startMins < endMins {
		if nowMins >= startMins && nowMins < endMins {
			return true, time.Date(localNow.Year(), localNow.Month(), localNow.Day(), eh, em, 0, 0, loc).UTC()
		}
		return false, time.Time{}
	}
	if nowMins >= startMins {
		return true, time.Date(localNow.Year(), localNow.Month(), localNow.Day()+1, eh, em, 0, 0, loc).UTC()
	}
	if nowMins < endMins {
		return true, time.Date(localNow.Year(), localNow.Month(), localNow.Day(), eh, em, 0, 0, loc).UTC()
	}
	return false, time.Time{}
}

func fakeParseClock(raw string) (int, int, bool) {
	if len(raw) != 5 || raw[2] != ':' {
		return 0, 0, false
	}
	h, errH := strconv.Atoi(raw[:2])
	m, errM := strconv.Atoi(raw[3:])
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

func (f *FakeCustd) handleListInbox(w http.ResponseWriter, r *http.Request, sub string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	unreadOnly := r.URL.Query().Get("unreadOnly") == "true"
	items := make([]custd.InAppNotification, 0)
	var unread int64
	for _, it := range f.s26.inboxBySub[sub] {
		if it.ReadAt == nil {
			unread++
		}
		if unreadOnly && it.ReadAt != nil {
			continue
		}
		items = append(items, *it)
	}
	writeJSON(w, http.StatusOK, custd.InboxResponse{Items: items, UnreadCount: unread})
}

func (f *FakeCustd) handleMarkInboxRead(w http.ResponseWriter, sub, notifID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	for _, it := range f.s26.inboxBySub[sub] {
		if it.ID == notifID {
			ts := now
			it.ReadAt = &ts
		}
	}
	writeJSON(w, http.StatusOK, custd.MarkReadResult{NotificationID: notifID, ReadAt: now})
}

func (f *FakeCustd) handleMarkAllInboxRead(w http.ResponseWriter, sub string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	var count int64
	for _, it := range f.s26.inboxBySub[sub] {
		if it.ReadAt == nil {
			ts := now
			it.ReadAt = &ts
			count++
		}
	}
	writeJSON(w, http.StatusOK, custd.MarkAllReadResult{UpdatedCount: count, ReadAt: now})
}

func (f *FakeCustd) handleGetPreferences(w http.ResponseWriter, envID, sub string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	prefs, ok := f.s26.prefsBySub[sub]
	if !ok {
		prefs = custd.NotificationPreferences{
			EnvironmentID:    envID,
			RecipientSubject: sub,
			Timezone:         "UTC",
			Locale:           "en",
			ChannelPrefs:     map[string]bool{},
			UpdatedAt:        f.now().UTC(),
		}
	}
	writeJSON(w, http.StatusOK, prefs)
}

func (f *FakeCustd) handleUpdatePreferences(w http.ResponseWriter, envID, sub string, body []byte) {
	var req custd.UpdatePreferencesRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := req.ChannelPrefs
	if ch == nil {
		ch = map[string]bool{}
	}
	prefs := custd.NotificationPreferences{
		EnvironmentID:     envID,
		RecipientSubject:  sub,
		QuietHoursEnabled: req.QuietHoursEnabled,
		QuietHoursStart:   req.QuietHoursStart,
		QuietHoursEnd:     req.QuietHoursEnd,
		Timezone:          req.Timezone,
		Locale:            req.Locale,
		ChannelPrefs:      ch,
		UpdatedAt:         f.now().UTC(),
	}
	f.s26.prefsBySub[sub] = prefs
	writeJSON(w, http.StatusOK, prefs)
}

func (f *FakeCustd) handleEnqueueJob(w http.ResponseWriter, envID string, body []byte) {
	var req custd.EnqueueJobRequest
	_ = json.Unmarshal(body, &req)
	if hasNUL(req.IdempotencyKey) || hasNUL(req.Payload) {
		writeInvalid(w, "invalid durable job request: idempotencyKey and payload must not contain a NUL character")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	job := f.newJobLocked(envID, &req)
	if existing := f.jobByIdempotencyKeyLocked(envID, job.IdempotencyKey); existing != nil {
		if !sameJobRequest(existing, job) {
			writeJobConflict(w, custd.ProblemCodeDurableJobIdempotencyConflict, "durable job idempotency key conflict")
			return
		}
		writeJSON(w, http.StatusOK, *existing)
		return
	}
	job.ID = f.nextUUIDLocked("01950000-0000-7000-8a00")
	f.s26.jobs[job.ID] = job
	writeJSON(w, http.StatusCreated, *job)
}

func (f *FakeCustd) newJobLocked(envID string, req *custd.EnqueueJobRequest) *custd.DurableJob {
	now := f.now().UTC()
	job := &custd.DurableJob{
		EnvironmentID:  envID,
		OrganisationID: strings.TrimSpace(req.OrganisationID),
		JobKey:         strings.TrimSpace(req.JobKey),
		TargetURL:      strings.TrimSpace(req.TargetURL),
		IdempotencyKey: strings.TrimSpace(req.IdempotencyKey),
		Status:         jobStatusQueued,
		MaxAttempts:    derefInt64(req.MaxAttempts),
		RunAfter:       now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if len(req.Payload) > 0 {
		job.Payload = req.Payload
	}
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = 5
	}
	if req.RunAfter != nil {
		job.RunAfter = *req.RunAfter
	}
	return job
}

func (f *FakeCustd) jobByIdempotencyKeyLocked(envID, key string) *custd.DurableJob {
	if key == "" {
		return nil
	}
	for _, job := range f.s26.jobs {
		if job.EnvironmentID == envID && job.IdempotencyKey == key {
			return job
		}
	}
	return nil
}

func sameJobRequest(a, b *custd.DurableJob) bool {
	return a.JobKey == b.JobKey && a.TargetURL == b.TargetURL && a.OrganisationID == b.OrganisationID &&
		reflect.DeepEqual(a.Payload, b.Payload)
}

func (f *FakeCustd) handleListJobs(w http.ResponseWriter) {
	f.mu.Lock()
	defer f.mu.Unlock()
	jobs := make([]custd.DurableJob, 0, len(f.s26.jobs))
	for _, j := range f.s26.jobs {
		jobs = append(jobs, *j)
	}
	writeJSON(w, http.StatusOK, custd.ListJobsResponse{Jobs: jobs})
}

func (f *FakeCustd) handleGetJobSigningSecret(w http.ResponseWriter) {
	f.mu.Lock()
	defer f.mu.Unlock()
	writeJSON(w, http.StatusOK, f.jobSigningSecretLocked())
}

func (f *FakeCustd) handleRotateJobSigningSecret(w http.ResponseWriter, body []byte) {
	var req custd.RotateSigningSecretRequest
	_ = json.Unmarshal(body, &req)
	revoke := req.RevokePrevious != nil && *req.RevokePrevious
	force := req.Force != nil && *req.Force
	f.mu.Lock()
	defer f.mu.Unlock()
	current := f.jobSigningSecretLocked()
	if current.PreviousSigningSecret != "" && !revoke && !force {
		writeJobConflict(w, custd.ProblemCodeSigningSecretRotationInProgress, "signing_secret_rotation_in_progress: previous secret grace window is active; "+
			"pass force=true to overwrite or revokePrevious=true to revoke")
		return
	}
	f.s26.previousJobSecret, f.s26.previousJobSecretExpires = "", nil
	if !revoke {
		expiresAt := f.now().UTC().Add(24 * time.Hour)
		f.s26.previousJobSecret, f.s26.previousJobSecretExpires = current.SigningSecret, &expiresAt
	}
	f.s26.jobSecret = "jobsec_" + f.nextUUIDLocked("rotated")
	writeJSON(w, http.StatusOK, f.jobSigningSecretLocked())
}

func (f *FakeCustd) jobSigningSecretLocked() custd.SigningSecretResponse {
	secret := custd.SigningSecretResponse{SigningSecret: f.s26.jobSecret}
	if expires := f.s26.previousJobSecretExpires; expires != nil && expires.After(f.now()) {
		expiresAt := *expires
		secret.PreviousSigningSecret = f.s26.previousJobSecret
		secret.PreviousSigningSecretExpiresAt = &expiresAt
	}
	return secret
}

func (f *FakeCustd) handleGetJob(w http.ResponseWriter, jobID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, ok := f.s26.jobs[jobID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "job not found", http.MethodGet, jobID)
		return
	}
	writeJSON(w, http.StatusOK, *job)
}

// SetJobStatus puts a durable job in a status that only Custd's runner sets, such as
// "needs_attention", so a test can retry it.
func (f *FakeCustd) SetJobStatus(jobID, status string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, ok := f.s26.jobs[jobID]
	if !ok {
		return fmt.Errorf("fake custd has no durable job %q", jobID)
	}
	job.Status = status
	job.UpdatedAt = f.now().UTC()
	return nil
}

func (f *FakeCustd) handleCancelJob(w http.ResponseWriter, jobID string) {
	f.changeJob(w, jobID, custd.ProblemCodeDurableJobNotCancellable, func(job *custd.DurableJob, now time.Time) string {
		switch job.Status {
		case jobStatusCancelled:
			return ""
		case jobStatusQueued, jobStatusNeedsAttention:
			job.Status, job.UpdatedAt = jobStatusCancelled, now
			return ""
		default:
			return fmt.Sprintf("durable job state conflict: job in status %q cannot be cancelled", job.Status)
		}
	})
}

func (f *FakeCustd) handleRetryJob(w http.ResponseWriter, jobID string) {
	f.changeJob(w, jobID, custd.ProblemCodeDurableJobNotRetryable, func(job *custd.DurableJob, now time.Time) string {
		if job.Status != jobStatusNeedsAttention {
			return "durable job state conflict: only needs_attention jobs can be retried"
		}
		job.Status, job.Attempts, job.LastError = jobStatusQueued, 0, ""
		job.RunAfter, job.UpdatedAt = now, now
		return ""
	})
}

// changeJob answers with the changed job, or 409 with code and the refusal change returns.
func (f *FakeCustd) changeJob(
	w http.ResponseWriter, jobID, code string, change func(*custd.DurableJob, time.Time) string,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job, ok := f.s26.jobs[jobID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "job not found", http.MethodPost, jobID)
		return
	}
	if refusal := change(job, f.now().UTC()); refusal != "" {
		writeJobConflict(w, code, refusal)
		return
	}
	writeJSON(w, http.StatusOK, *job)
}

// writeInvalid answers a job or webhook request Custd's notification service cannot accept.
func writeInvalid(w http.ResponseWriter, detail string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"success": false, "detail": detail})
}

// hasNUL reports whether a string, or any string or object key inside a decoded JSON value, holds a NUL.
func hasNUL(value any) bool {
	switch typed := value.(type) {
	case string:
		return strings.ContainsRune(typed, 0)
	case []any:
		return slices.ContainsFunc(typed, hasNUL)
	case map[string]any:
		for key, item := range typed {
			if hasNUL(key) || hasNUL(item) {
				return true
			}
		}
	}
	return false
}

// writeJobConflict answers a refused durable job call as Custd's notification service does.
func writeJobConflict(w http.ResponseWriter, code, detail string) {
	writeJSON(w, http.StatusConflict, map[string]any{"success": false, "code": code, "detail": detail})
}

func (f *FakeCustd) handleCustomerWebhooks(w http.ResponseWriter, r *http.Request, envID, orgID string, rest []string, body []byte) {
	switch {
	case len(rest) == 0 && r.Method == http.MethodPost:
		f.handleCreateCustomerWebhook(w, envID, orgID, body)
	case len(rest) == 0 && r.Method == http.MethodGet:
		f.handleListCustomerWebhooks(w, orgID)
	case len(rest) == 1 && rest[0] == "emit" && r.Method == http.MethodPost:
		f.handleEmitCustomerWebhook(w, envID, orgID, body)
	case len(rest) == 1 && r.Method == http.MethodPatch:
		f.handleUpdateCustomerWebhook(w, orgID, rest[0], body)
	case len(rest) == 1 && r.Method == http.MethodDelete:
		f.mu.Lock()
		delete(f.s26.webhooksByOrg[orgID], rest[0])
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case len(rest) == 2 && rest[1] == "deliveries" && r.Method == http.MethodGet:
		f.handleListWebhookDeliveries(w, rest[0])
	case len(rest) == 3 && rest[0] == "deliveries" && rest[2] == "replay" && r.Method == http.MethodPost:
		f.handleReplayWebhookDelivery(w, rest[1])
	default:
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
	}
}

func (f *FakeCustd) handleCreateCustomerWebhook(w http.ResponseWriter, envID, orgID string, body []byte) {
	var req custd.CreateWebhookRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	id := f.nextUUIDLocked("01950000-0000-7000-8b00")
	secret := fmt.Sprintf("whsec_fake_%012d", f.seq)
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	wh := custd.CustomerWebhook{
		ID:             id,
		EnvironmentID:  envID,
		OrganisationID: orgID,
		URL:            req.URL,
		Events:         slices.Clone(req.Events),
		Enabled:        enabled,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if f.s26.webhooksByOrg[orgID] == nil {
		f.s26.webhooksByOrg[orgID] = make(map[string]*fakeWebhookEntry)
	}
	f.s26.webhooksByOrg[orgID][id] = &fakeWebhookEntry{webhook: wh, signingSecret: secret}
	writeJSON(w, http.StatusCreated, custd.CreateWebhookResponse{
		ID:             wh.ID,
		EnvironmentID:  wh.EnvironmentID,
		OrganisationID: wh.OrganisationID,
		URL:            wh.URL,
		Events:         wh.Events,
		Enabled:        wh.Enabled,
		SigningSecret:  secret,
		CreatedAt:      wh.CreatedAt,
		UpdatedAt:      wh.UpdatedAt,
	})
}

func (f *FakeCustd) handleListCustomerWebhooks(w http.ResponseWriter, orgID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := make([]custd.CustomerWebhook, 0, len(f.s26.webhooksByOrg[orgID]))
	for _, entry := range f.s26.webhooksByOrg[orgID] {
		list = append(list, entry.webhook)
	}
	writeJSON(w, http.StatusOK, custd.ListWebhooksResponse{Webhooks: list})
}

func (f *FakeCustd) handleUpdateCustomerWebhook(w http.ResponseWriter, orgID, webhookID string, body []byte) {
	var req custd.UpdateWebhookRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	entry, ok := f.s26.webhooksByOrg[orgID][webhookID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "webhook not found", http.MethodPatch, webhookID)
		return
	}
	if req.URL != "" {
		entry.webhook.URL = req.URL
	}
	if req.Events != nil {
		entry.webhook.Events = slices.Clone(req.Events)
	}
	if req.Enabled != nil {
		entry.webhook.Enabled = *req.Enabled
	}
	var rotated string
	if derefBool(req.RotateSecret) {
		rotated = fmt.Sprintf("whsec_rotated_%012d", f.seq+1)
		entry.signingSecret = rotated
	}
	entry.webhook.UpdatedAt = f.now().UTC()
	writeJSON(w, http.StatusOK, custd.UpdateWebhookResponse{
		ID:             entry.webhook.ID,
		EnvironmentID:  entry.webhook.EnvironmentID,
		OrganisationID: entry.webhook.OrganisationID,
		URL:            entry.webhook.URL,
		Events:         entry.webhook.Events,
		Enabled:        entry.webhook.Enabled,
		SigningSecret:  rotated,
		CreatedAt:      entry.webhook.CreatedAt,
		UpdatedAt:      entry.webhook.UpdatedAt,
	})
}

func (f *FakeCustd) handleEmitCustomerWebhook(w http.ResponseWriter, envID, orgID string, body []byte) {
	var req custd.EmitWebhookRequest
	_ = json.Unmarshal(body, &req)
	if hasNUL(req.EventID) {
		writeInvalid(w, "invalid customer webhook request: eventId must not contain a NUL character")
		return
	}
	if hasNUL(req.Payload) {
		writeInvalid(w, "invalid customer webhook request: payload must not contain a NUL character")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	eventID := req.EventID
	if eventID == "" {
		eventID = f.nextUUIDLocked("01950000-0000-7000-8c00")
	}
	deliveries := make([]custd.WebhookDelivery, 0)
	for _, entry := range f.s26.webhooksByOrg[orgID] {
		if !entry.webhook.Enabled {
			continue
		}
		if !slices.Contains(entry.webhook.Events, req.EventType) && !slices.Contains(entry.webhook.Events, "*") {
			continue
		}
		did := f.nextUUIDLocked("01950000-0000-7000-8d00")
		del := custd.WebhookDelivery{
			ID:             did,
			EnvironmentID:  envID,
			OrganisationID: orgID,
			WebhookID:      entry.webhook.ID,
			EventType:      req.EventType,
			EventID:        eventID,
			Status:         "delivered",
			Attempts:       1,
			CreatedAt:      now,
		}
		f.s26.deliveriesByID[did] = &del
		deliveries = append(deliveries, del)
	}
	writeJSON(w, http.StatusAccepted, custd.EmitWebhookResponse{
		EventID:      eventID,
		MatchedCount: int64(len(deliveries)),
		Deliveries:   deliveries,
	})
}

func (f *FakeCustd) handleListWebhookDeliveries(w http.ResponseWriter, webhookID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := make([]custd.WebhookDelivery, 0)
	for _, del := range f.s26.deliveriesByID {
		if del.WebhookID == webhookID {
			list = append(list, *del)
		}
	}
	writeJSON(w, http.StatusOK, custd.ListDeliveriesResponse{Deliveries: list})
}

func (f *FakeCustd) handleReplayWebhookDelivery(w http.ResponseWriter, deliveryID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	del, ok := f.s26.deliveriesByID[deliveryID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "delivery not found", http.MethodPost, deliveryID)
		return
	}
	del.Attempts++
	writeJSON(w, http.StatusOK, *del)
}

func (f *FakeCustd) handleProcessingStep6(w http.ResponseWriter, r *http.Request, parts []string, body []byte) {
	if len(parts) < 3 {
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
		return
	}
	if parts[1] == "pdf" {
		f.handleProcessingPDF(w, r, parts[2], body)
		return
	}
	if len(parts) >= 4 && parts[1] == "organisations" {
		f.handleProcessingOrgStep6(w, r, parts[2], parts[3:], body)
		return
	}
	writeUnsupportedRoute(w, r.Method, r.URL.Path)
}

func (f *FakeCustd) handleProcessingPDF(w http.ResponseWriter, r *http.Request, action string, body []byte) {
	switch {
	case action == "templates" && r.Method == http.MethodPost:
		var req custd.PublishPDFTemplateRequest
		_ = json.Unmarshal(body, &req)
		f.mu.Lock()
		ver := int64(1)
		for _, t := range f.s26.pdfTemplates {
			if t.TemplateKey == req.TemplateKey && t.Version >= ver {
				ver = t.Version + 1
			}
		}
		rec := custd.TemplateRecord{
			TemplateKey:  req.TemplateKey,
			Version:      ver,
			Name:         req.Name,
			HTMLTemplate: req.HTMLTemplate,
			CreatedAt:    f.now().UTC(),
		}
		f.s26.pdfTemplates = append(f.s26.pdfTemplates, rec)
		f.mu.Unlock()
		writeJSON(w, http.StatusCreated, rec)
	case action == "templates" && r.Method == http.MethodGet:
		filter := r.URL.Query().Get("templateKey")
		f.mu.Lock()
		list := make([]custd.TemplateRecord, 0, len(f.s26.pdfTemplates))
		for _, t := range f.s26.pdfTemplates {
			if filter == "" || t.TemplateKey == filter {
				list = append(list, t)
			}
		}
		f.mu.Unlock()
		writeJSON(w, http.StatusOK, custd.ListPDFTemplatesResponse{Templates: list})
	case action == "render" && r.Method == http.MethodPost:
		var req custd.RenderPDFRequest
		_ = json.Unmarshal(body, &req)
		pdfBytes := []byte("%PDF-1.4\n%fake-pdf\n%%EOF\n")
		filename := req.Filename
		if filename == "" {
			filename = req.TemplateKey + ".pdf"
		}
		ver := derefInt64(req.Version)
		if ver <= 0 {
			ver = 1
		}
		writeJSON(w, http.StatusOK, custd.RenderPDFResponse{
			TemplateKey: req.TemplateKey,
			Version:     ver,
			Filename:    filename,
			ContentType: "application/pdf",
			ByteSize:    int64(len(pdfBytes)),
			PdfBase64:   base64.StdEncoding.EncodeToString(pdfBytes),
		})
	default:
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
	}
}

func (f *FakeCustd) handleProcessingOrgStep6(w http.ResponseWriter, r *http.Request, orgID string, sub []string, body []byte) {
	switch {
	case len(sub) == 2 && sub[0] == "search" && sub[1] == "documents" && r.Method == http.MethodPut:
		f.handleSearchIndex(w, orgID, body)
	case len(sub) == 3 && sub[0] == "search" && sub[1] == "documents" && r.Method == http.MethodDelete:
		f.mu.Lock()
		delete(f.s26.searchDocsByOrg[orgID], sub[2])
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case len(sub) == 2 && sub[0] == "search" && sub[1] == "query" && r.Method == http.MethodPost:
		f.handleSearchQuery(w, orgID, body)
	case len(sub) == 1 && sub[0] == "imports" && r.Method == http.MethodPost:
		f.handleCSVImportCreate(w, orgID, body)
	case len(sub) == 2 && sub[0] == "imports" && r.Method == http.MethodGet:
		f.handleCSVImportGet(w, orgID, sub[1])
	case len(sub) == 3 && sub[0] == "imports" && sub[2] == "mapping" && r.Method == http.MethodPut:
		f.handleCSVImportMapping(w, orgID, sub[1], body)
	case len(sub) == 3 && sub[0] == "imports" && sub[2] == "rows" && r.Method == http.MethodPatch:
		f.handleCSVImportPatchRows(w, orgID, sub[1], body)
	case len(sub) == 3 && sub[0] == "imports" && sub[2] == "commit" && r.Method == http.MethodPost:
		f.handleCSVImportCommit(w, orgID, sub[1])
	case len(sub) == 3 && sub[0] == "imports" && sub[2] == "undo" && r.Method == http.MethodPost:
		f.handleCSVImportUndo(w, orgID, sub[1])
	case len(sub) == 2 && sub[0] == "exports" && sub[1] == "csv" && r.Method == http.MethodPost:
		f.handleCSVExport(w, body)
	default:
		writeUnsupportedRoute(w, r.Method, r.URL.Path)
	}
}

func (f *FakeCustd) handleSearchIndex(w http.ResponseWriter, orgID string, body []byte) {
	var req custd.IndexSearchDocumentsRequest
	_ = json.Unmarshal(body, &req)
	if slices.ContainsFunc(req.Documents, func(doc custd.Document) bool { return doc.RequiredPermissions == nil }) {
		writeProblem(w, http.StatusUnprocessableEntity, "search_permissions_required",
			"every document must set requiredPermissions; use [] to show it to the whole organisation",
			http.MethodPut, "search/documents")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.s26.searchDocsByOrg[orgID] == nil {
		f.s26.searchDocsByOrg[orgID] = make(map[string]custd.Document)
	}
	for _, doc := range req.Documents {
		f.s26.searchDocsByOrg[orgID][doc.DocID] = doc
	}
	writeJSON(w, http.StatusOK, custd.IndexSearchDocumentsResponse{Indexed: int64(len(req.Documents))})
}

func (f *FakeCustd) handleSearchQuery(w http.ResponseWriter, orgID string, body []byte) {
	var req custd.SearchQueryRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	needle := strings.ToLower(req.Query)
	hits := make([]custd.Hit, 0)
	for _, doc := range f.s26.searchDocsByOrg[orgID] {
		if len(req.EntityTypes) > 0 && !slices.Contains(req.EntityTypes, doc.EntityType) {
			continue
		}
		if len(doc.RequiredPermissions) > 0 && !hasAllPerms(req.CallerPermissions, doc.RequiredPermissions) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(doc.Title+" "+doc.Body), needle) {
			continue
		}
		hits = append(hits, custd.Hit{
			DocID:      doc.DocID,
			EntityType: doc.EntityType,
			Title:      doc.Title,
			Snippet:    doc.Body,
			Score:      1.0,
			UpdatedAt:  f.now().UTC(),
		})
	}
	writeJSON(w, http.StatusOK, custd.QueryResult{Hits: hits, Total: int64(len(hits))})
}

func hasAllPerms(caller, required []string) bool {
	for _, p := range required {
		if !slices.Contains(caller, p) {
			return false
		}
	}
	return true
}

func (f *FakeCustd) handleCSVImportCreate(w http.ResponseWriter, orgID string, body []byte) {
	var req custd.CreateCSVImportRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now().UTC()
	id := f.nextUUIDLocked("01950000-0000-7000-8e00")
	records, _ := csv.NewReader(strings.NewReader(req.CSVContent)).ReadAll()
	var headers []string
	rows := make([]custd.RowRecord, 0)
	if len(records) > 0 {
		headers = records[0]
		for i, rec := range records[1:] {
			raw := make(map[string]string, len(headers))
			mapped := make(map[string]any, len(headers))
			for j, h := range headers {
				if j < len(rec) {
					raw[h] = rec[j]
					mapped[h] = rec[j]
				}
			}
			rows = append(rows, custd.RowRecord{RowNumber: int64(i + 1), Raw: raw, Mapped: mapped, Valid: true})
		}
	}
	mapping := req.Mapping
	if mapping == nil {
		mapping = map[string]string{}
	}
	detail := custd.ImportDetail{
		ImportID:  id,
		Filename:  req.Filename,
		Status:    "staged",
		Headers:   headers,
		Mapping:   mapping,
		Schema:    req.Schema,
		TotalRows: int64(len(rows)),
		ValidRows: int64(len(rows)),
		ErrorRows: 0,
		Rows:      rows,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if f.s26.importsByOrg[orgID] == nil {
		f.s26.importsByOrg[orgID] = make(map[string]*fakeCSVImport)
	}
	f.s26.importsByOrg[orgID][id] = &fakeCSVImport{detail: detail}
	writeJSON(w, http.StatusCreated, detail)
}

func (f *FakeCustd) handleCSVImportGet(w http.ResponseWriter, orgID, importID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	imp, ok := f.s26.importsByOrg[orgID][importID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "import not found", http.MethodGet, importID)
		return
	}
	writeJSON(w, http.StatusOK, imp.detail)
}

func (f *FakeCustd) handleCSVImportMapping(w http.ResponseWriter, orgID, importID string, body []byte) {
	var req custd.UpdateCSVMappingRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	imp, ok := f.s26.importsByOrg[orgID][importID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "import not found", http.MethodPut, importID)
		return
	}
	imp.detail.Mapping = req.Mapping
	imp.detail.UpdatedAt = f.now().UTC()
	writeJSON(w, http.StatusOK, summaryFromDetail(imp.detail))
}

func (f *FakeCustd) handleCSVImportPatchRows(w http.ResponseWriter, orgID, importID string, body []byte) {
	var req custd.PatchCSVRowsRequest
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	defer f.mu.Unlock()
	imp, ok := f.s26.importsByOrg[orgID][importID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "import not found", http.MethodPatch, importID)
		return
	}
	for _, patch := range req.Rows {
		for i := range imp.detail.Rows {
			if imp.detail.Rows[i].RowNumber == patch.RowNumber {
				for k, v := range patch.Values {
					imp.detail.Rows[i].Mapped[k] = v
				}
				imp.detail.Rows[i].Valid = true
			}
		}
	}
	imp.detail.UpdatedAt = f.now().UTC()
	writeJSON(w, http.StatusOK, summaryFromDetail(imp.detail))
}

func (f *FakeCustd) handleCSVImportCommit(w http.ResponseWriter, orgID, importID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	imp, ok := f.s26.importsByOrg[orgID][importID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "import not found", http.MethodPost, importID)
		return
	}
	now := f.now().UTC()
	imp.detail.Status = "committed"
	imp.detail.CommittedAt = &now
	writeJSON(w, http.StatusOK, custd.CommitResult{
		ImportID:      importID,
		BatchID:       f.nextUUIDLocked("01950000-0000-7000-8f00"),
		Status:        "committed",
		CommittedRows: imp.detail.ValidRows,
		SkippedRows:   imp.detail.ErrorRows,
		CommittedAt:   now,
	})
}

func (f *FakeCustd) handleCSVImportUndo(w http.ResponseWriter, orgID, importID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	imp, ok := f.s26.importsByOrg[orgID][importID]
	if !ok {
		writeProblem(w, http.StatusNotFound, "not_found", "import not found", http.MethodPost, importID)
		return
	}
	now := f.now().UTC()
	imp.detail.Status = "undone"
	imp.detail.UndoneAt = &now
	writeJSON(w, http.StatusOK, custd.UndoResult{
		ImportID:   importID,
		Status:     "undone",
		UndoneRows: imp.detail.ValidRows,
		UndoneAt:   now,
	})
}

func (f *FakeCustd) handleCSVExport(w http.ResponseWriter, body []byte) {
	var req custd.ProcessingCSVExportRequest
	_ = json.Unmarshal(body, &req)
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write(req.Columns)
	for _, row := range req.Rows {
		vals := make([]string, len(req.Columns))
		for i, col := range req.Columns {
			s := fmt.Sprint(row[col])
			if req.NeutralizeFormulas && len(s) > 0 && strings.ContainsRune("=+-@", rune(s[0])) {
				s = "'" + s
			}
			vals[i] = s
		}
		_ = cw.Write(vals)
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func summaryFromDetail(d custd.ImportDetail) custd.ImportSummary {
	return custd.ImportSummary{
		ImportID:    d.ImportID,
		Filename:    d.Filename,
		Status:      d.Status,
		Headers:     d.Headers,
		Mapping:     d.Mapping,
		Schema:      d.Schema,
		TotalRows:   d.TotalRows,
		ValidRows:   d.ValidRows,
		ErrorRows:   d.ErrorRows,
		CommittedAt: d.CommittedAt,
		UndoneAt:    d.UndoneAt,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func derefBool(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}
