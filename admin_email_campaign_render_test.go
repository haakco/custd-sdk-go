package custd

import (
	"encoding/json"
	"testing"
)

func TestCampaignRenderResultDecodesVerifiedCompanySlug(t *testing.T) {
	var result CampaignRenderResult
	if err := json.Unmarshal([]byte(lifecycleExample(t, "renderCampaignEmailRevision", "maximal")), &result); err != nil {
		t.Fatalf("decode campaign render response: %v", err)
	}
	if result.CompanySlug != "example" {
		t.Fatalf("CompanySlug = %q, want example", result.CompanySlug)
	}
}
