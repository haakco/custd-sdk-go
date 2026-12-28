package custd_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	custd "github.com/haakco/custd-sdk-go/v3"
	"github.com/haakco/custd-sdk-go/v3/custdtest"
)

const otherGatewayEnvironment = "01a104c3-fd1a-7f2e-9c54-5d3b4a1c9f10"

type gatewayFixture struct {
	EnvironmentID          string                     `json:"environmentId"`
	OrganisationID         string                     `json:"organisationId"`
	Subject                string                     `json:"subject"`
	ImportID               string                     `json:"importId"`
	ServerCredentialRoutes []string                   `json:"serverCredentialRoutes"`
	ImportFields           []custd.AppUserImportField `json:"importFields"`
	Cases                  []gatewayCase              `json:"cases"`
}

type gatewayCase struct {
	Name              string   `json:"name"`
	Role              string   `json:"role"`
	Permissions       []string `json:"permissions"`
	ImportPermissions []string `json:"importPermissions"`
	Request           struct {
		Method    string            `json:"method"`
		Path      string            `json:"path"`
		Query     map[string]string `json:"query"`
		Body      json.RawMessage   `json:"body"`
		BodyBytes int               `json:"bodyBytes"`
		Token     string            `json:"token"`
	} `json:"request"`
	Upstream []gatewayUpstream `json:"upstream"`
	Response struct {
		Status int `json:"status"`
		Body   any `json:"body"`
	} `json:"response"`
	AppRows   []custd.AppUserImportedRow `json:"appRows"`
	AppFails  bool                       `json:"appFails"`
	AppUndone bool                       `json:"appUndone"`
}

type gatewayUpstream struct {
	Method   string            `json:"method"`
	Path     string            `json:"path"`
	Query    map[string]string `json:"query"`
	Body     any               `json:"body"`
	Status   int               `json:"status"`
	Response json.RawMessage   `json:"response"`
}

func readGatewayFixture(t *testing.T, name string, target any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "contract-fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

// scriptedCustd answers the fixture's upstream calls in order; FakeCustd answers the rest.
type scriptedCustd struct {
	t       *testing.T
	fixture *gatewayFixture
	fake    *custdtest.FakeCustd
	calls   []gatewayUpstream
}

func (s *scriptedCustd) Do(req *http.Request) (*http.Response, error) {
	server := false
	for _, prefix := range s.fixture.ServerCredentialRoutes {
		server = server || strings.HasPrefix(req.URL.Path, prefix)
	}
	if !server {
		return s.fake.Do(req)
	}
	if len(s.calls) == 0 {
		s.t.Errorf("unexpected upstream call %s %s", req.Method, req.URL)
		return nil, errors.New("unexpected call")
	}
	want := s.calls[0]
	s.calls = s.calls[1:]
	s.check(&want, req)
	contentType := "application/json"
	if want.Status >= http.StatusBadRequest {
		contentType = "application/problem+json"
	}
	return &http.Response{
		StatusCode: want.Status, Request: req, Header: http.Header{"Content-Type": {contentType}},
		Body: io.NopCloser(bytes.NewReader(want.Response)),
	}, nil
}

func (s *scriptedCustd) check(want *gatewayUpstream, req *http.Request) {
	query := map[string]string{}
	for name := range req.URL.Query() {
		query[name] = req.URL.Query().Get(name)
	}
	if want.Method != req.Method || want.Path != req.URL.Path || !maps.Equal(want.Query, query) {
		s.t.Errorf("upstream call = %s %s, want %s %s %v", req.Method, req.URL, want.Method, want.Path, want.Query)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer server-credential" {
		s.t.Errorf("upstream credential = %q", got)
	}
	if want.Body == nil {
		return
	}
	var body any
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || !reflect.DeepEqual(body, want.Body) {
		s.t.Errorf("upstream body = %v (%v), want %v", body, err, want.Body)
	}
}

func TestAppUserGatewayContract(t *testing.T) {
	var fixture gatewayFixture
	readGatewayFixture(t, "app-user-gateway.json", &fixture)
	for i := range fixture.Cases {
		t.Run(fixture.Cases[i].Name, func(t *testing.T) { runGatewayCase(t, &fixture, &fixture.Cases[i]) })
	}
}

func runGatewayCase(t *testing.T, fixture *gatewayFixture, test *gatewayCase) {
	fake := custdtest.NewFakeCustd(custdtest.Options{EnvironmentID: fixture.EnvironmentID})
	upstream := &scriptedCustd{t: t, fixture: fixture, fake: fake, calls: test.Upstream}
	client := custd.NewClient(&custd.ClientConfig{
		BaseURL: "https://api.custd.test", APIKey: "server-credential", EnvironmentID: fixture.EnvironmentID,
		Issuer: fake.Issuer(), ApplicationAudience: fake.Audience(), HTTPClient: upstream, FlushInterval: time.Hour,
	})
	var rows []custd.AppUserImportedRow
	undone := false
	gateway, err := custd.NewAppUserGateway(client.App, custd.AppUserGatewayConfig{Imports: custd.AppUserGatewayImports{
		Fields: fixture.ImportFields, Permissions: test.ImportPermissions,
		OnCommitted: func(_ context.Context, principal custd.ApplicationPrincipal, importID string, batch []custd.AppUserImportedRow) error {
			if test.AppFails || principal.OrganisationID != fixture.OrganisationID || importID != fixture.ImportID {
				return errors.New("database password is hunter2")
			}
			rows = append(rows, batch...)
			return nil
		},
		OnUndone: func(context.Context, custd.ApplicationPrincipal, string) error {
			undone = true
			return nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}

	query := url.Values{}
	for name, value := range test.Request.Query {
		query.Set(name, value)
	}
	body := []byte(test.Request.Body)
	if test.Request.BodyBytes > 0 {
		body = bytes.Repeat([]byte("x"), test.Request.BodyBytes)
	}
	answer := gateway.Handle(context.Background(), &custd.AppUserGatewayRequest{
		Method: test.Request.Method, Path: test.Request.Path, Query: query, Body: body,
		BearerToken: gatewayToken(t, fake, fixture, test),
	})

	var got any
	if len(answer.Body) > 0 {
		if err := json.Unmarshal(answer.Body, &got); err != nil {
			t.Fatal(err)
		}
	}
	if answer.Status != test.Response.Status || !reflect.DeepEqual(withoutNulls(got), withoutNulls(test.Response.Body)) {
		t.Errorf("answer = %d %s\nwant %d %v", answer.Status, answer.Body, test.Response.Status, test.Response.Body)
	}
	if len(upstream.calls) != 0 {
		t.Errorf("upstream calls not made: %v", upstream.calls)
	}
	if !reflect.DeepEqual(rows, test.AppRows) || undone != test.AppUndone {
		t.Errorf("app received rows %v, undone %v", rows, undone)
	}
}

func gatewayToken(t *testing.T, fake *custdtest.FakeCustd, fixture *gatewayFixture, test *gatewayCase) string {
	t.Helper()
	if test.Request.Token == "none" {
		return ""
	}
	principal := custdtest.FakePrincipal{
		Subject: fixture.Subject, OrganisationID: fixture.OrganisationID, Role: test.Role, Permissions: test.Permissions,
	}
	if test.Request.Token == "otherEnvironment" {
		principal.EnvironmentID = otherGatewayEnvironment
	}
	token, err := fake.MintToken(principal)
	if err != nil {
		t.Fatal(err)
	}
	if test.Request.Token == "forged" {
		return token[:len(token)-8] + "AAAAAAAA"
	}
	return token
}

// withoutNulls drops null fields: null and absent are the same answer.
func withoutNulls(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for name, item := range typed {
			if item == nil {
				delete(typed, name)
				continue
			}
			typed[name] = withoutNulls(item)
		}
	case []any:
		for i := range typed {
			typed[i] = withoutNulls(typed[i])
		}
	}
	return value
}

func TestAppUserGatewayServesHTTPUnderAPrefix(t *testing.T) {
	fake := custdtest.NewFakeCustd()
	gateway, err := custd.NewAppUserGateway(fake.Client().App, custd.AppUserGatewayConfig{})
	if err != nil {
		t.Fatal(err)
	}
	token, err := fake.MintToken(custdtest.FakePrincipal{Subject: "person-1", OrganisationID: "org-1", Role: "member"})
	if err != nil {
		t.Fatal(err)
	}
	handler := http.StripPrefix(custd.AppUserGatewayPrefix, gateway)
	for path, want := range map[string]int{
		"/api/custd/team/members": http.StatusOK, "/api/custd/team/members/a%2Fb": http.StatusNotFound,
	} {
		request := httptest.NewRequest(http.MethodGet, path, http.NoBody)
		request.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != want || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s = %d %s", path, recorder.Code, recorder.Body)
		}
	}
}

type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) {
	b.t.Error("the gateway read the body of a request it refuses")
	return 0, io.EOF
}

func TestAppUserGatewayRefusesBeforeReadingTheBody(t *testing.T) {
	fake := custdtest.NewFakeCustd()
	gateway, err := custd.NewAppUserGateway(fake.Client().App, custd.AppUserGatewayConfig{})
	if err != nil {
		t.Fatal(err)
	}
	token, err := fake.MintToken(custdtest.FakePrincipal{Subject: "person-1", OrganisationID: "org-1", Role: "viewer"})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path, authorization string
		want                int
	}{
		{"/csv-imports", "", http.StatusUnauthorized},
		{"/csv-imports", "Bearer invalid", http.StatusUnauthorized},
		{"/csv-imports", "Bearer " + token, http.StatusForbidden},
		{"/unknown", "Bearer " + token, http.StatusNotFound},
	} {
		request := httptest.NewRequest(http.MethodPost, test.path, unreadBody{t})
		request.Header.Set("Authorization", test.authorization)
		recorder := httptest.NewRecorder()
		gateway.ServeHTTP(recorder, request)
		if recorder.Code != test.want {
			t.Errorf("POST %s with %q = %d %s, want %d", test.path, test.authorization, recorder.Code, recorder.Body, test.want)
		}
	}
}

func TestFakeCustdRefusesAppUserTokensLikeCustd(t *testing.T) {
	var fixture gatewayFixture
	readGatewayFixture(t, "app-user-gateway.json", &fixture)
	fake := custdtest.NewFakeCustd()
	token, err := fake.MintToken(custdtest.FakePrincipal{Subject: fixture.Subject})
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range fixture.ServerCredentialRoutes {
		request := httptest.NewRequest(http.MethodGet, prefix+"environments/"+fixture.EnvironmentID+"/plans", http.NoBody)
		request.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		fake.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s answered %d", prefix, recorder.Code)
		}
	}
}

func TestVerifySignatureContract(t *testing.T) {
	var fixture struct {
		Cases []struct {
			Name             string `json:"name"`
			Secret           string `json:"secret"`
			Header           string `json:"header"`
			BodyBase64       string `json:"bodyBase64"`
			NowUnix          int64  `json:"nowUnix"`
			ToleranceSeconds int64  `json:"toleranceSeconds"`
			Valid            bool   `json:"valid"`
		} `json:"cases"`
	}
	readGatewayFixture(t, "custd-signature.json", &fixture)
	for _, test := range fixture.Cases {
		body, err := base64.StdEncoding.DecodeString(test.BodyBase64)
		if err != nil {
			t.Fatal(err)
		}
		got := custd.VerifySignature(custd.SignatureInput{
			Secret: test.Secret, Header: test.Header, Body: body, Now: time.Unix(test.NowUnix, 0),
			Tolerance: time.Duration(test.ToleranceSeconds) * time.Second,
		})
		if got != test.Valid {
			t.Errorf("%s: got %v", test.Name, got)
		}
	}
}
