package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestPrepareEntitySharesUsesActiveShares(t *testing.T) {
	c := roleServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/authz/shares/entities/grn::::stream:stream-id/prepare" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
			"entity":"grn::::stream:stream-id",
			"active_shares":[{"grant":"grn::::grant:g1","grantee":"grn::::user:u1","capability":"manage"}],
			"selected_grantee_capabilities":{}
		}`))
	})

	got, err := c.PrepareEntityShares("grn::::stream:stream-id")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.ActiveShares) != 1 || got.ActiveShares[0].Capability != "manage" {
		t.Fatalf("active shares not decoded: %+v", got)
	}
}

func TestUpdateEntitySharesSendsCompleteMap(t *testing.T) {
	c := roleServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/authz/shares/entities/grn::::dashboard:view-id" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body EntityShareRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.SelectedGranteeCapabilities) != 2 || body.SelectedGranteeCapabilities["grn::::user:u1"] != "view" || body.SelectedGranteeCapabilities["grn::::builtin-team:everyone"] != "manage" {
			t.Fatalf("complete sharing map not sent: %#v", body.SelectedGranteeCapabilities)
		}
		_, _ = w.Write([]byte(`{"active_shares":[]}`))
	})

	_, err := c.UpdateEntityShares("grn::::dashboard:view-id", map[string]string{
		"grn::::user:u1":               "view",
		"grn::::builtin-team:everyone": "manage",
	})
	if err != nil {
		t.Fatal(err)
	}
}
