package custd

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

const (
	deletionProjectURL     = "http://localhost:8080/api/v1/admin/auth-projects/project-1"
	deletionEnvironmentURL = deletionProjectURL + "/environments/environment-1"
	deletionShopSite       = "01957abc-0000-7000-8000-000000000002"
)

var deletionOwner = AuthProjectRequestOptions{OwningUserUUID: authProjectOwningUser}

func deletionClient(t *testing.T, status int, name string) (*AuthProjectAdminClient, *captureDoer) {
	t.Helper()
	var answers map[string]json.RawMessage
	if err := json.Unmarshal(readContractFixture(t, "auth-project-deletion.json"), &answers); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	client, doer := newSurfaceClient(t, status, string(answers[name]))
	return client.Admin.AuthProjects, doer
}

func TestAuthProjectDeletionPreviewsNameSitesAndRefusal(t *testing.T) {
	projects, doer := deletionClient(t, http.StatusOK, "environmentPreview")
	environment, err := projects.PreviewEnvironmentDeletion(t.Context(), "project-1", "environment-1", deletionOwner)
	if err != nil {
		t.Fatalf("PreviewEnvironmentDeletion: %v", err)
	}
	assertAuthProjectRequest(t, doer.requests[0], http.MethodGet, deletionEnvironmentURL+"/deletion-preview", authProjectOwningUser, "")
	if environment.Refusal != AuthProjectLoginAddressHeldCode || !environment.CanDeleteLinkedSites ||
		environment.Releases != 3 || environment.Released.ProfileValues != 3 {
		t.Fatalf("preview = %+v", environment)
	}
	if len(environment.ManagedSites) != 1 || len(environment.LinkedSites) != 2 ||
		environment.LinkedSites[0].SiteUUID != deletionShopSite || environment.LinkedSites[0].ErrorIssues != 7 {
		t.Fatalf("sites = %+v, %+v", environment.ManagedSites, environment.LinkedSites)
	}

	projects, doer = deletionClient(t, http.StatusOK, "projectPreview")
	project, err := projects.PreviewProjectDeletion(t.Context(), "project-1", deletionOwner)
	if err != nil {
		t.Fatalf("PreviewProjectDeletion: %v", err)
	}
	assertAuthProjectRequest(t, doer.requests[0], http.MethodGet, deletionProjectURL+"/deletion-preview", authProjectOwningUser, "")
	if project.Refusal != "" || project.CanDeleteLinkedSites || project.Released.Environments != 1 {
		t.Fatalf("preview = %+v", project)
	}
}

func TestAuthProjectDeletesNameLinkedSites(t *testing.T) {
	projects, doer := deletionClient(t, http.StatusOK, "environmentReceipt")
	environment, err := projects.DeleteEnvironment(t.Context(), "project-1", "environment-1",
		AuthProjectEnvironmentDeletionRequest{ConfirmSlug: "staging", DeleteLinkedSiteUUIDs: []string{deletionShopSite}}, deletionOwner)
	if err != nil {
		t.Fatalf("DeleteEnvironment: %v", err)
	}
	named, _ := decodeAuthProjectBody(t, doer.requests[0])["deleteLinkedSiteUuids"].([]any)
	if len(named) != 1 || named[0] != deletionShopSite {
		t.Fatalf("named sites = %v", named)
	}
	if environment.DeletedLinkedSites[0].SiteUUID != deletionShopSite || environment.ActiveSites[0].Name != "Acme blog" {
		t.Fatalf("receipt = %+v", environment)
	}

	projects, doer = deletionClient(t, http.StatusOK, "projectReceipt")
	project, err := projects.DeleteProject(t.Context(), "project-1", AuthProjectDeletionRequest{ConfirmSlug: "acme"}, deletionOwner)
	if err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	if _, sent := decodeAuthProjectBody(t, doer.requests[0])["deleteLinkedSiteUuids"]; sent {
		t.Fatal("a delete that names no site sent a list")
	}
	if len(project.DeletedLinkedSites) != 1 || len(project.ActiveSites) != 1 {
		t.Fatalf("receipt = %+v", project)
	}
}

func TestAuthProjectDeletesOneLinkedSite(t *testing.T) {
	projects, doer := deletionClient(t, http.StatusOK, "deletedSite")
	site, err := projects.DeleteEnvironmentLinkedSite(t.Context(), "project-1", "environment-1", deletionShopSite, deletionOwner)
	if err != nil {
		t.Fatalf("DeleteEnvironmentLinkedSite: %v", err)
	}
	assertAuthProjectRequest(t, doer.requests[0], http.MethodDelete, deletionEnvironmentURL+"/linked-sites/"+deletionShopSite, authProjectOwningUser, "")
	if site.SiteUUID != deletionShopSite || site.EnvironmentID != "environment-1" || site.ErrorIssues != 7 {
		t.Fatalf("site = %+v", site)
	}

	projects, _ = deletionClient(t, http.StatusConflict, "linkedSiteChanged")
	_, err = projects.DeleteEnvironmentLinkedSite(t.Context(), "project-1", "environment-1", deletionShopSite, deletionOwner)
	var refused *RequestError
	if !errors.As(err, &refused) || refused.Problem == nil || refused.Problem.Code != AuthProjectLinkedSiteChangedCode {
		t.Fatalf("refusal = %v", err)
	}
}
