package custd

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppHostingOrgDatabasesAndStorageFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "contract-fixtures", "app-hosting.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Declaration          AppHostingDeclaration               `json:"declaration"`
		OrgDatabase          AppHostingOrgDatabase               `json:"orgDatabase"`
		OrgDatabaseList      AppHostingOrgDatabaseList           `json:"orgDatabaseList"`
		FleetMigration       AppHostingFleetMigration            `json:"fleetMigration"`
		ScopedRestoreRequest AppHostingOrgDatabaseRestoreRequest `json:"scopedRestoreRequest"`
		ScopedRestore        AppHostingScopedDatabaseRestore     `json:"scopedRestore"`
		RetireRequest        AppHostingOrgDatabaseRetireRequest  `json:"retireRequest"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Declaration.Database == nil || !*fixture.Declaration.Database.PerOrganisation || len(fixture.Declaration.Storage) != 1 {
		t.Fatalf("declaration = %+v", fixture.Declaration)
	}
	assertDatabaseStorageGib(t, fixture.Declaration.Database)
	assertQueuedScopedRestore(t, fixture.ScopedRestore)
	orgID := fixture.OrgDatabase.OrganisationUUID
	migID := fixture.FleetMigration.MigrationUUID
	doer := newCaptureDoer(http.StatusOK, `{"orgDatabases":[],"migrationUuid":"`+migID+`","organisationUuid":"`+orgID+`","uuid":"r-1","status":"completed"}`)
	client := newAdminTestClient(t, doer, "http://localhost:8080")
	ctx := context.Background()

	if _, err := client.AppHosting.EnsureOrgDatabase(ctx, appHostingSurfaceEnv, " "); err == nil {
		t.Fatal("EnsureOrgDatabase accepted empty org UUID")
	}
	if _, err := client.AppHosting.ListOrgDatabases(ctx, appHostingSurfaceEnv); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppHosting.EnsureOrgDatabase(ctx, appHostingSurfaceEnv, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppHosting.OrgDatabase(ctx, appHostingSurfaceEnv, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppHosting.StartOrgDatabaseFleetMigration(ctx, appHostingSurfaceEnv, "5"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppHosting.OrgDatabaseFleetMigration(ctx, appHostingSurfaceEnv, migID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppHosting.RetryOrgDatabaseFleetMigration(ctx, appHostingSurfaceEnv, migID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppHosting.RestoreOrgDatabase(ctx, appHostingSurfaceEnv, orgID, fixture.ScopedRestoreRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppHosting.RetireOrgDatabase(ctx, appHostingSurfaceEnv, orgID, fixture.RetireRequest); err != nil {
		t.Fatal(err)
	}
	if len(doer.requests) != 8 || !strings.HasSuffix(doer.requests[7].URL, "/org-databases/"+orgID+"/retire") {
		t.Fatalf("unexpected requests: %+v", doer.requests)
	}
}

// assertQueuedScopedRestore proves an unfinished restore reads its phase and keeps its null fields nil.
func assertQueuedScopedRestore(t *testing.T, restore AppHostingScopedDatabaseRestore) {
	t.Helper()
	if restore.Phase != "queued" || restore.RequestedAt != "2026-12-15T18:00:00Z" ||
		restore.FailureReason != nil || restore.CompletedAt != nil {
		t.Fatalf("scoped restore = %+v", restore)
	}
}

// assertDatabaseStorageGib proves storageGib round-trips and stays omitted when unset (server default 2 GiB).
func assertDatabaseStorageGib(t *testing.T, database *AppHostingDatabase) {
	t.Helper()
	if database.StorageGib == nil || *database.StorageGib != 8 {
		t.Fatalf("database storageGib = %v, want 8", database.StorageGib)
	}
	encoded, err := json.Marshal(database)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"storageGib":8`) {
		t.Fatalf("encoded database = %s, want storageGib 8", encoded)
	}
	unsized, err := json.Marshal(AppHostingDatabase{Engine: "postgres"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(unsized), "storageGib") {
		t.Fatalf("unsized database = %s, want storageGib omitted", unsized)
	}
}
