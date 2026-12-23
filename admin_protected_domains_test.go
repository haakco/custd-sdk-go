package custd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
)

const protectedDomainTestBase = "http://localhost:8080/api/v1"

func protectedDomainFixture(t *testing.T, key string) string {
	t.Helper()
	return recordedFixture(t, "protected-domains.json", key)
}

func assertProtectedDomainRequest(t *testing.T, req *fakeRequest, method, path string, body map[string]any) {
	t.Helper()
	if req.Method != method || req.URL != protectedDomainTestBase+path {
		t.Fatalf("request = %s %s, want %s %s", req.Method, req.URL, method, path)
	}
	if body == nil {
		return
	}
	var sent map[string]any
	if err := json.Unmarshal(req.Body, &sent); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sent, body) {
		t.Fatalf("body = %v, want %v", sent, body)
	}
}

func TestProtectedDomainExportIsConditional(t *testing.T) {
	var etag string
	if err := json.Unmarshal([]byte(protectedDomainFixture(t, "etag")), &etag); err != nil {
		t.Fatal(err)
	}
	doer := newCaptureDoer(http.StatusOK, protectedDomainFixture(t, "export"))
	doer.headers = map[string]string{"ETag": etag}
	sync := newAdminTestClient(t, doer, "http://localhost:8080").Admin.ProtectedDomainSync

	export, err := sync.Export(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if export.NotModified || export.ETag != etag || len(export.Names) != 3 ||
		export.Names[0] != (ProtectedDomainExportName{Name: "absa.co.za", Source: ProtectedDomainSourceOperator}) {
		t.Fatalf("export = %+v", export)
	}
	doer.status, doer.body = http.StatusNotModified, ""
	unchanged, err := sync.Export(context.Background(), etag)
	if err != nil {
		t.Fatal(err)
	}
	if !unchanged.NotModified || unchanged.ETag != etag || unchanged.Names != nil {
		t.Fatalf("unchanged = %+v", unchanged)
	}
	assertProtectedDomainRequest(t, doer.requests[1], http.MethodGet, "/protected-domains/export", nil)
	if doer.requests[0].Header("If-None-Match") != "" || doer.requests[1].Header("If-None-Match") != etag {
		t.Fatal("only the second export is conditional")
	}
}

func TestProtectedDomainSyncChangesCarryTheStaffReference(t *testing.T) {
	doer := newCaptureDoer(http.StatusCreated, protectedDomainFixture(t, "domain"))
	sync := newAdminTestClient(t, doer, "http://localhost:8080").Admin.ProtectedDomainSync

	added, err := sync.Add(context.Background(),
		ProtectedDomainSyncAddRequest{Name: "absa.co.za", Reason: "Bank", StaffReference: "staff-1"})
	if err != nil || added.Source != ProtectedDomainSourceOperator || added.CreatedAt.IsZero() {
		t.Fatalf("added = %+v, %v", added, err)
	}
	doer.status, doer.body = http.StatusConflict, protectedDomainFixture(t, "rankingProblem")
	err = sync.Remove(context.Background(), "google.com",
		ProtectedDomainSyncRemoveRequest{Reason: "Mistake", StaffReference: "staff-1"})
	var refusal *RequestError
	if !errors.As(err, &refusal) || refusal.StatusCode != http.StatusConflict ||
		refusal.Problem == nil || refusal.Problem.Code != ProtectedDomainRankingCode {
		t.Fatalf("refusal = %v", err)
	}
	assertProtectedDomainRequest(t, doer.requests[0], http.MethodPost, "/protected-domains",
		map[string]any{"name": "absa.co.za", "reason": "Bank", "staffReference": "staff-1"})
	assertProtectedDomainRequest(t, doer.requests[1], http.MethodDelete, "/protected-domains/google.com",
		map[string]any{"reason": "Mistake", "staffReference": "staff-1"})
}

func TestProtectedDomainOperatorRoutes(t *testing.T) {
	ctx := context.Background()
	doer := newCaptureDoer(http.StatusOK, protectedDomainFixture(t, "list"))
	operator := newAdminTestClient(t, doer, "http://localhost:8080").Admin.ProtectedDomains

	page, err := operator.List(ctx, ProtectedDomainListOptions{
		Search: "absa", Source: ProtectedDomainSourceRanking, Limit: 50, Offset: 100,
	})
	if err != nil || page.Total != 9001 || len(page.ProtectedDomains) != 2 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	doer.body = protectedDomainFixture(t, "domain")
	if _, err := operator.Add(ctx, ProtectedDomainAddRequest{Name: "absa.co.za", Reason: "Bank"}); err != nil {
		t.Fatal(err)
	}
	doer.body = protectedDomainFixture(t, "held")
	held, err := operator.ListHeldNames(ctx)
	if err != nil || held.HeldNames[0].Surface != ProtectedDomainSurfaceSignIn || held.HeldNames[0].ProtectedBy != "absa.co.za" {
		t.Fatalf("held = %+v, %v", held, err)
	}
	doer.body = protectedDomainFixture(t, "exceptionList")
	exceptions, err := operator.ListExceptions(ctx, ProtectedDomainExceptionListOptions{Search: "acme"})
	if err != nil || exceptions.Total != 1 || exceptions.Exceptions[0].CompanyName != "Acme Inc" {
		t.Fatalf("exceptions = %+v, %v", exceptions, err)
	}
	doer.body = protectedDomainFixture(t, "exception")
	allowed, err := operator.AllowException(ctx,
		ProtectedDomainExceptionRequest{CompanySlug: "acme", Name: "absa.co.za", Reason: "Our client"})
	if err != nil || allowed.ExceptionUUID == "" {
		t.Fatalf("allowed = %+v, %v", allowed, err)
	}
	doer.status, doer.body = http.StatusNoContent, ""
	if err := errors.Join(operator.Remove(ctx, "d/1", "Mistake"), operator.WithdrawException(ctx, "e-1", "Left")); err != nil {
		t.Fatal(err)
	}

	want := []struct {
		method, path string
		body         map[string]any
	}{
		{http.MethodGet, "/admin/protected-domains?limit=50&offset=100&search=absa&source=ranking", nil},
		{http.MethodPost, "/admin/protected-domains", map[string]any{"name": "absa.co.za", "reason": "Bank"}},
		{http.MethodGet, "/admin/protected-domains/held", nil},
		{http.MethodGet, "/admin/protected-domain-exceptions?search=acme", nil},
		{
			http.MethodPost, "/admin/protected-domain-exceptions",
			map[string]any{"companySlug": "acme", "name": "absa.co.za", "reason": "Our client"},
		},
		{http.MethodDelete, "/admin/protected-domains/d%2F1", map[string]any{"reason": "Mistake"}},
		{http.MethodDelete, "/admin/protected-domain-exceptions/e-1", map[string]any{"reason": "Left"}},
	}
	for i, expected := range want {
		assertProtectedDomainRequest(t, doer.requests[i], expected.method, expected.path, expected.body)
	}
}
