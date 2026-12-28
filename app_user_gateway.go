package custd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// AppUserGatewayPrefix is where the Custd React components expect the gateway.
const AppUserGatewayPrefix = "/api/custd"

const (
	gatewayMaxBodyBytes       = 1 << 20
	gatewayMaxImportBodyBytes = 10 << 20
	gatewayImportPreviewRows  = 100
	gatewayImportBatchRows    = 500
	gatewayAdministratorRole  = "administrator"
	gatewayMemberRole         = "member"
	gatewayImportCommitted    = "committed"
	gatewayImportUndone       = "undone"
)

const (
	gatewayUnauthorized        = "unauthorized"
	gatewaySignInUnavailable   = "sign_in_unavailable"
	gatewayNotFound            = "not_found"
	gatewayBodyTooLarge        = "body_too_large"
	gatewayInvalidRequest      = "invalid_request"
	gatewayImportNotAllowed    = "import_not_allowed"
	gatewayImportHandlerFailed = "import_handler_failed"
	gatewayConflict            = "conflict"
	gatewayRateLimited         = "rate_limited"
	gatewayCustdUnavailable    = "custd_unavailable"
	gatewayPrivilegeRefused    = "privilege_escalation_refused"
	gatewayInvalidImportState  = "invalid_import_state"
)

var gatewayIdentifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

var gatewayMessages = map[string]string{
	gatewayUnauthorized:            "Sign in again to continue.",
	gatewaySignInUnavailable:       "Sign-in could not be checked. Try again shortly.",
	gatewayNotFound:                "Not found.",
	gatewayBodyTooLarge:            "The request is too large.",
	gatewayInvalidRequest:          "The request is not valid.",
	gatewayImportNotAllowed:        "Your role does not allow importing data.",
	gatewayImportHandlerFailed:     "The import was saved but the app could not finish it. Try again.",
	gatewayConflict:                "This was changed by someone else. Reload and try again.",
	gatewayRateLimited:             "Too many requests. Try again shortly.",
	gatewayCustdUnavailable:        "This is unavailable right now. Try again shortly.",
	"organisation_not_found":       "This organisation no longer exists.",
	"membership_not_found":         "This person is no longer a member.",
	"invitation_not_found":         "This invitation no longer exists.",
	"invitation_conflict":          "This person is already a member or already invited.",
	"role_unknown":                 "This role does not exist.",
	gatewayPrivilegeRefused:        "Your role does not allow this change.",
	"last_administrator_protected": "The last administrator cannot be changed or removed.",
	"import_not_found":             "This import no longer exists.",
	"import_row_not_found":         "This row no longer exists in the import.",
	"import_has_errors":            "Fix or skip the rows with errors before importing.",
	gatewayInvalidImportState:      "This import can no longer be changed.",
	"invalid_csv_import":           "This CSV file or its column mapping is not valid.",
}

// AppUserImportField is one column people can import, checked by Custd.
type AppUserImportField struct {
	FieldRule
	// Label is what the import screen shows.
	Label string `json:"label,omitempty"`
}

// AppUserImportedRow is one valid row of a committed import. Values is keyed by field name.
type AppUserImportedRow struct {
	RowNumber int64          `json:"rowNumber"`
	Values    map[string]any `json:"values"`
}

// AppUserGatewayImports configures CSV imports.
type AppUserGatewayImports struct {
	// Fields are the columns your app accepts. The browser cannot change them.
	Fields []AppUserImportField
	// Roles may import. Default administrator and member, unless Permissions is set.
	Roles []string
	// Permissions may import; any one is enough.
	Permissions []string
	// OnCommitted stores the valid rows of a committed import in your app, at
	// most 500 at a time. A retry repeats rows, so key what you store by
	// importID and RowNumber.
	OnCommitted func(ctx context.Context, principal ApplicationPrincipal, importID string, rows []AppUserImportedRow) error
	// OnUndone removes what OnCommitted stored. It may be repeated.
	OnUndone func(ctx context.Context, principal ApplicationPrincipal, importID string) error
}

// AppUserGatewayConfig configures NewAppUserGateway.
type AppUserGatewayConfig struct {
	// Verifier defaults to app.Verifier().
	Verifier *ApplicationTokenVerifier
	Imports  AppUserGatewayImports
}

// AppUserGatewayRequest is one app-user request.
type AppUserGatewayRequest struct {
	Method string
	// Path is the escaped path after the prefix, for example /team/members.
	Path  string
	Query url.Values
	Body  []byte
	// BearerToken is the app user's access token, without "Bearer".
	BearerToken string
}

// AppUserGatewayResponse is the answer to send. Body is JSON, or empty with status 204.
type AppUserGatewayResponse struct {
	Status int
	Body   []byte
}

// AppUserGateway gives a signed-in app user the Custd screens of their own
// organisation: organisations, team, inbox, notification preferences, plan and
// CSV imports. The person, environment and organisation always come from the
// verified token, never from the request, and only its fixed routes exist.
//
//	mux.Handle(custd.AppUserGatewayPrefix+"/", http.StripPrefix(custd.AppUserGatewayPrefix, gateway))
type AppUserGateway struct {
	app      *AppClient
	verifier *ApplicationTokenVerifier
	imports  AppUserGatewayImports
	routes   []gatewayRoute
}

type gatewayCall struct {
	principal ApplicationPrincipal
	id        string
	query     url.Values
	body      []byte
}

type gatewayRoute struct {
	method string
	// path uses "*" for one identifier.
	path    string
	imports bool
	status  int
	run     func(ctx context.Context, call *gatewayCall) (any, error)
}

type gatewayRefusal struct {
	status int
	code   string
}

func (e *gatewayRefusal) Error() string { return "custd: app user gateway: " + e.code }

func refuseGateway(status int, code string) error { return &gatewayRefusal{status: status, code: code} }

func invalidGatewayRequest() error {
	return refuseGateway(http.StatusBadRequest, gatewayInvalidRequest)
}

// NewAppUserGateway builds the gateway from the server's own app client.
func NewAppUserGateway(app *AppClient, config AppUserGatewayConfig) (*AppUserGateway, error) {
	verifier := config.Verifier
	if verifier == nil {
		var err error
		if verifier, err = app.Verifier(); err != nil {
			return nil, err
		}
	}
	gateway := &AppUserGateway{app: app, verifier: verifier, imports: config.Imports}
	gateway.routes = slices.Concat(gateway.teamRoutes(), gateway.personalRoutes(), gateway.importRoutes())
	return gateway, nil
}

// ServeHTTP answers a request whose prefix was stripped with http.StripPrefix.
func (g *AppUserGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		token = ""
	}
	request := &AppUserGatewayRequest{
		Method: r.Method, Path: r.URL.EscapedPath(), Query: r.URL.Query(), BearerToken: token,
	}
	writeGatewayResponse(w, g.respond(r.Context(), request, func(maxBytes int) ([]byte, error) {
		body, err := io.ReadAll(io.LimitReader(r.Body, int64(maxBytes)+1))
		if err != nil {
			return nil, invalidGatewayRequest()
		}
		return body, nil
	}))
}

func writeGatewayResponse(w http.ResponseWriter, response AppUserGatewayResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(response.Status)
	_, _ = w.Write(response.Body)
}

// Handle answers one request. A refusal or failure is a response with
// {"error", "message"}.
func (g *AppUserGateway) Handle(ctx context.Context, request *AppUserGatewayRequest) AppUserGatewayResponse {
	return g.respond(ctx, request, func(int) ([]byte, error) { return request.Body, nil })
}

// gatewayBodyReader returns the request body, which may stop one byte past maxBytes. It is called only for a
// request whose route and token were accepted.
type gatewayBodyReader func(maxBytes int) ([]byte, error)

func (g *AppUserGateway) respond(
	ctx context.Context, request *AppUserGatewayRequest, readBody gatewayBodyReader,
) AppUserGatewayResponse {
	route, result, err := g.answer(ctx, request, readBody)
	if err != nil {
		return gatewayFailure(err)
	}
	if result == nil {
		return AppUserGatewayResponse{Status: http.StatusNoContent}
	}
	body, err := json.Marshal(result)
	if err != nil {
		return gatewayFailure(err)
	}
	return AppUserGatewayResponse{Status: route.status, Body: body}
}

func (g *AppUserGateway) answer(
	ctx context.Context, request *AppUserGatewayRequest, readBody gatewayBodyReader,
) (*gatewayRoute, any, error) {
	route, id := g.match(request.Method, request.Path)
	if route == nil {
		return nil, nil, refuseGateway(http.StatusNotFound, gatewayNotFound)
	}
	principal, err := g.authenticate(ctx, request.BearerToken)
	if err != nil {
		return nil, nil, err
	}
	if route.imports && !g.mayImport(&principal) {
		return nil, nil, refuseGateway(http.StatusForbidden, gatewayImportNotAllowed)
	}
	maxBytes := gatewayMaxBodyBytes
	if route.path == "/csv-imports" {
		maxBytes = gatewayMaxImportBodyBytes
	}
	body, err := readBody(maxBytes)
	if err != nil {
		return nil, nil, err
	}
	if len(body) > maxBytes {
		return nil, nil, refuseGateway(http.StatusRequestEntityTooLarge, gatewayBodyTooLarge)
	}
	result, err := route.run(ctx, &gatewayCall{principal: principal, id: id, query: request.Query, body: body})
	return route, result, err
}

func (g *AppUserGateway) match(method, path string) (*gatewayRoute, string) {
	segments := strings.Split(path, "/")
	for i := range g.routes {
		route := &g.routes[i]
		if route.method != method {
			continue
		}
		if id, ok := matchGatewayPath(strings.Split(route.path, "/"), segments); ok {
			return route, id
		}
	}
	return nil, ""
}

func matchGatewayPath(pattern, segments []string) (string, bool) {
	if len(pattern) != len(segments) {
		return "", false
	}
	id := ""
	for i, part := range pattern {
		if part == "*" && gatewayIdentifier.MatchString(segments[i]) {
			id = segments[i]
			continue
		}
		if part != segments[i] {
			return "", false
		}
	}
	return id, true
}

func (g *AppUserGateway) authenticate(ctx context.Context, token string) (ApplicationPrincipal, error) {
	principal, err := g.verifier.Verify(ctx, token)
	if errors.Is(err, ErrApplicationTokenKeysUnavailable) {
		return principal, refuseGateway(http.StatusServiceUnavailable, gatewaySignInUnavailable)
	}
	if err != nil {
		return principal, refuseGateway(http.StatusUnauthorized, gatewayUnauthorized)
	}
	return principal, nil
}

func (g *AppUserGateway) mayImport(principal *ApplicationPrincipal) bool {
	roles := g.imports.Roles
	if roles == nil && len(g.imports.Permissions) == 0 {
		roles = []string{gatewayAdministratorRole, gatewayMemberRole}
	}
	return slices.ContainsFunc(g.imports.Permissions, principal.HasPermission) ||
		slices.ContainsFunc(roles, func(role string) bool { return holdsGatewayRole(principal, role) })
}

func holdsGatewayRole(principal *ApplicationPrincipal, role string) bool {
	return principal.Role == role || slices.Contains(principal.Roles, role)
}

type gatewayOrganisations struct {
	PrincipalOrganisationsResponse
	CurrentOrganisationID string `json:"currentOrganisationId"`
}

type gatewayInvitation struct {
	Invitation OrgInvitation `json:"invitation"`
	ExpiresAt  time.Time     `json:"expiresAt"`
}

func (g *AppUserGateway) teamRoutes() []gatewayRoute {
	teams := g.app.Teams
	return []gatewayRoute{
		{method: http.MethodGet, path: "/organisations", status: http.StatusOK, run: g.listOrganisations},
		{method: http.MethodGet, path: "/team/members", status: http.StatusOK, run: func(ctx context.Context, call *gatewayCall) (any, error) {
			return teams.ListMembers(ctx, call.principal.OrganisationID)
		}},
		{method: http.MethodPost, path: "/team/invitations", status: http.StatusCreated, run: g.invite},
		{method: http.MethodDelete, path: "/team/invitations/*", run: func(ctx context.Context, call *gatewayCall) (any, error) {
			return nil, teams.RevokeInvitation(ctx, call.principal.OrganisationID, call.id, call.principal.Subject)
		}},
		{method: http.MethodPut, path: "/team/members/*/roles", status: http.StatusOK, run: g.updateRoles},
		{method: http.MethodDelete, path: "/team/members/*", run: func(ctx context.Context, call *gatewayCall) (any, error) {
			return nil, teams.RemoveMember(ctx, call.principal.OrganisationID, call.id, call.principal.Subject)
		}},
	}
}

func (g *AppUserGateway) listOrganisations(ctx context.Context, call *gatewayCall) (any, error) {
	organisations, err := g.app.Teams.ListPrincipalOrganisations(ctx, call.principal.Subject)
	if err != nil {
		return nil, err
	}
	return gatewayOrganisations{
		PrincipalOrganisationsResponse: *organisations, CurrentOrganisationID: call.principal.OrganisationID,
	}, nil
}

func (g *AppUserGateway) invite(ctx context.Context, call *gatewayCall) (any, error) {
	var input struct {
		Email *string  `json:"email"`
		Role  string   `json:"role"`
		Roles []string `json:"roles"`
	}
	if err := decodeGatewayBody(call.body, &input); err != nil {
		return nil, err
	}
	if input.Email == nil {
		return nil, invalidGatewayRequest()
	}
	created, err := g.app.Teams.CreateInvitation(ctx, call.principal.OrganisationID, OrgInvitationCreateRequest{
		Email: *input.Email, Role: input.Role, Roles: input.Roles, ActorSubject: call.principal.Subject,
	})
	if err != nil {
		return nil, err
	}
	// Custd emails the invitation. Its token would let the inviter accept as the invited person.
	return gatewayInvitation{Invitation: created.Invitation, ExpiresAt: created.ExpiresAt}, nil
}

func (g *AppUserGateway) updateRoles(ctx context.Context, call *gatewayCall) (any, error) {
	var input struct {
		Role  string   `json:"role"`
		Roles []string `json:"roles"`
	}
	if err := decodeGatewayBody(call.body, &input); err != nil {
		return nil, err
	}
	return g.app.Teams.UpdateMemberRoles(ctx, call.principal.OrganisationID, call.id, OrgMemberRolesUpdateRequest{
		Role: input.Role, Roles: input.Roles, ActorSubject: call.principal.Subject,
	})
}

func (g *AppUserGateway) personalRoutes() []gatewayRoute {
	inbox, entitlements := g.app.Inbox, g.app.Entitlements
	return []gatewayRoute{
		{method: http.MethodGet, path: "/notifications/inbox", status: http.StatusOK, run: g.listInbox},
		{method: http.MethodPost, path: "/notifications/inbox/*/read", status: http.StatusOK, run: func(ctx context.Context, call *gatewayCall) (any, error) {
			return inbox.MarkRead(ctx, call.principal.Subject, call.id)
		}},
		{method: http.MethodPost, path: "/notifications/inbox/read-all", status: http.StatusOK, run: func(ctx context.Context, call *gatewayCall) (any, error) {
			return inbox.MarkAllRead(ctx, call.principal.Subject, call.principal.OrganisationID, MarkAllReadRequest{})
		}},
		{method: http.MethodGet, path: "/notifications/preferences", status: http.StatusOK, run: func(ctx context.Context, call *gatewayCall) (any, error) {
			return inbox.GetPreferences(ctx, call.principal.Subject)
		}},
		{method: http.MethodPut, path: "/notifications/preferences", status: http.StatusOK, run: g.updatePreferences},
		{method: http.MethodGet, path: "/billing/plan", status: http.StatusOK, run: func(ctx context.Context, call *gatewayCall) (any, error) {
			return entitlements.GetOrgPlan(ctx, call.principal.OrganisationID)
		}},
		{method: http.MethodGet, path: "/billing/plans", status: http.StatusOK, run: func(ctx context.Context, _ *gatewayCall) (any, error) {
			return entitlements.ListPlans(ctx)
		}},
	}
}

func (g *AppUserGateway) listInbox(ctx context.Context, call *gatewayCall) (any, error) {
	limit, err := gatewayNumber(call.query, "limit", 0)
	if err != nil {
		return nil, err
	}
	unreadOnly, err := gatewayBoolean(call.query, "unreadOnly")
	if err != nil {
		return nil, err
	}
	return g.app.Inbox.List(ctx, call.principal.Subject, call.principal.OrganisationID, unreadOnly, limit)
}

func (g *AppUserGateway) updatePreferences(ctx context.Context, call *gatewayCall) (any, error) {
	var input struct {
		QuietHoursEnabled *bool           `json:"quietHoursEnabled"`
		Timezone          *string         `json:"timezone"`
		ChannelPrefs      map[string]bool `json:"channelPrefs"`
		Locale            string          `json:"locale"`
		QuietHoursStart   string          `json:"quietHoursStart"`
		QuietHoursEnd     string          `json:"quietHoursEnd"`
	}
	if err := decodeGatewayBody(call.body, &input); err != nil {
		return nil, err
	}
	if input.QuietHoursEnabled == nil || input.Timezone == nil {
		return nil, invalidGatewayRequest()
	}
	return g.app.Inbox.UpdatePreferences(ctx, call.principal.Subject, UpdatePreferencesRequest{
		QuietHoursEnabled: *input.QuietHoursEnabled, Timezone: *input.Timezone, ChannelPrefs: input.ChannelPrefs,
		Locale: input.Locale, QuietHoursStart: input.QuietHoursStart, QuietHoursEnd: input.QuietHoursEnd,
	})
}

func gatewayFailure(err error) AppUserGatewayResponse {
	refusal := gatewayRefusalFor(err)
	body, _ := json.Marshal(struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}{refusal.code, gatewayMessages[refusal.code]})
	return AppUserGatewayResponse{Status: refusal.status, Body: body}
}

func gatewayRefusalFor(err error) *gatewayRefusal {
	var refusal *gatewayRefusal
	if errors.As(err, &refusal) {
		return refusal
	}
	unavailable := &gatewayRefusal{http.StatusBadGateway, gatewayCustdUnavailable}
	var requestErr *RequestError
	if !errors.As(err, &requestErr) {
		return unavailable
	}
	code := gatewayProblemCode(requestErr)
	known := func(fallback string) *gatewayRefusal {
		if _, ok := gatewayMessages[code]; !ok {
			code = fallback
		}
		return &gatewayRefusal{requestErr.StatusCode, code}
	}
	switch requestErr.StatusCode {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return known(gatewayInvalidRequest)
	case http.StatusNotFound:
		return known(gatewayNotFound)
	case http.StatusConflict:
		return known(gatewayConflict)
	case http.StatusTooManyRequests:
		return &gatewayRefusal{http.StatusTooManyRequests, gatewayRateLimited}
	case http.StatusForbidden:
		// Any other 403 is about the server's credential, not about the person.
		if code == gatewayPrivilegeRefused {
			return &gatewayRefusal{http.StatusForbidden, code}
		}
	}
	return unavailable
}

func gatewayProblemCode(err *RequestError) string {
	if err.Problem == nil {
		return ""
	}
	return err.Problem.Code
}

// decodeGatewayBody reads a JSON object into target. Unknown fields are
// ignored: only the fields a route names ever reach Custd.
func decodeGatewayBody(body []byte, target any) error {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return nil
	}
	if body[0] != '{' || json.Unmarshal(body, target) != nil {
		return invalidGatewayRequest()
	}
	return nil
}

func gatewayNumber(query url.Values, name string, fallback int64) (int64, error) {
	value := query.Get(name)
	if value == "" {
		return fallback, nil
	}
	number, err := strconv.ParseUint(value, 10, 31)
	if err != nil {
		return 0, invalidGatewayRequest()
	}
	return int64(number), nil
}

func gatewayBoolean(query url.Values, name string) (bool, error) {
	switch query.Get(name) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, invalidGatewayRequest()
	}
}
