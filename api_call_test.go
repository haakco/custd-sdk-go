package custd

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func callClient(company string) *CustdClient {
	return &CustdClient{config: ClientConfig{BaseURL: "https://api.example.test/", ActingCompanySlug: company}}
}

func TestCallRefusesWhatWouldReachAnotherRoute(t *testing.T) {
	for _, value := range []string{"", " ", ".", "..", " .. "} {
		call := apiCall{surface: plainSurface, method: http.MethodGet, path: "/things/{thingId}", values: []string{value}}
		if _, err := callClient("").callRequest(&call); err == nil || !strings.Contains(err.Error(), "thingId is required") {
			t.Errorf("value %q: error = %v, want a refusal that names thingId", value, err)
		}
	}
}

func TestCallFillsTheRouteInOrder(t *testing.T) {
	call := apiCall{path: "/things/{thingId}/parts/{partId}/state", values: []string{"a/b", "c d"}}
	got, err := call.route()
	if want := "/things/a%2Fb/parts/c%20d/state"; err != nil || got != want {
		t.Fatalf("route = %q, %v, want %q", got, err, want)
	}
}

func TestCallNeedsItsQueryAndItsKey(t *testing.T) {
	for name, test := range map[string]struct {
		call apiCall
		want string
	}{
		"query": {apiCall{query: url.Values{"q": nil}, needs: []string{"q"}}, "q is required"},
		"key":   {apiCall{needsKey: true}, "an idempotency key is required"},
		"blank key": {
			apiCall{needsKey: true, headers: map[string]string{idempotencyKeyHeader: " "}}, "an idempotency key is required",
		},
	} {
		if _, err := callClient("").callRequest(&test.call); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error = %v, want %q", name, err, test.want)
		}
	}
}

func TestCallSendsTheActingCompanyWhereTheRouteReadsIt(t *testing.T) {
	for name, test := range map[string]struct {
		call          apiCall
		query, header string
	}{
		"admin":         {apiCall{surface: adminSurface, actingCompany: true}, "acme", ""},
		"named company": {apiCall{surface: adminSurface, actingCompany: true, query: url.Values{"companySlug": {"other"}}}, "other", ""},
		"plain":         {apiCall{surface: plainSurface}, "", ""},
		"cleanup jobs":  {apiCall{surface: plainSurface, companyHeader: true}, "", "acme"},
	} {
		request, err := callClient("acme").callRequest(&test.call)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sent, err := url.Parse(request.URL)
		if err != nil {
			t.Fatal(err)
		}
		if got := sent.Query().Get("companySlug"); got != test.query {
			t.Errorf("%s: companySlug = %q, want %q", name, got, test.query)
		}
		if got := request.Headers[supportContextHeader]; got != test.header {
			t.Errorf("%s: %s = %q, want %q", name, supportContextHeader, got, test.header)
		}
	}
}

func TestCheckCompleteRefusesAPartialAnswer(t *testing.T) {
	type part struct {
		ID string `json:"id"`
	}
	type answer struct {
		At    time.Time `json:"at"`
		Note  string    `json:"note,omitempty"`
		Parts []part    `json:"parts"`
	}
	for body, want := range map[string]string{
		`{"at":"2026-01-02T03:04:05Z","parts":[{"id":"a"}]}`: "",
		`{"at":"2026-01-02T03:04:05Z","parts":null}`:         "",
		`{"at":null,"parts":[]}`:                             "answer has no at",
		`{"at":"2026-01-02T03:04:05Z"}`:                      "answer has no parts",
		`{"at":"2026-01-02T03:04:05Z","parts":[{}]}`:         "part has no id",
	} {
		err := checkComplete([]byte(body), reflect.TypeFor[*answer]())
		if (err == nil) != (want == "") || (err != nil && err.Error() != want) {
			t.Errorf("%s: error = %v, want %q", body, err, want)
		}
	}
}

func TestOptionalBodyIsSentOnlyWhenItSaysSomething(t *testing.T) {
	type body struct{ Reason string }
	if got := optionalBody(body{}); got != nil {
		t.Errorf("empty body = %v, want none", got)
	}
	if got := optionalBody(body{Reason: "left"}); got != (body{Reason: "left"}) {
		t.Errorf("body = %v, want it unchanged", got)
	}
}
