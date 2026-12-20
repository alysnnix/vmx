package manifest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManifestHardening(t *testing.T) {
	rec := httptest.NewRecorder()
	ServePage(rec, "https://vmx.example.com/'><script>")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "<script>") {
		t.Fatalf("manifest page not escaped: code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	ServeCallback(rec2, httptest.NewRequest(http.MethodGet, "/setup/callback?code=valid123", nil), "secret")
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated callback status = %d, want 401", rec2.Code)
	}

	req3 := httptest.NewRequest(http.MethodGet, "/setup/callback?code=../../repos", nil)
	req3.Header.Set("Authorization", "Bearer secret")
	rec3 := httptest.NewRecorder()
	ServeCallback(rec3, req3, "secret")
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("traversal code status = %d, want 400", rec3.Code)
	}
}
