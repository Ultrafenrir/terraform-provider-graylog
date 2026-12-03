package client

import (
	"net/http"
	"reflect"
	"testing"
)

func TestListPermissionsSortsNamespacesAndActions(t *testing.T) {
	c := roleServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/system/permissions" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
  "permissions": {
    "streams": ["read", "create", "edit"],
    "roles": ["read", "create"]
  }
}`))
	})

	got, err := c.ListPermissions()
	if err != nil {
		t.Fatalf("ListPermissions: %v", err)
	}
	want := []PermissionNamespace{
		{Name: "roles", Actions: []string{"create", "read"}},
		{Name: "streams", Actions: []string{"create", "edit", "read"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("permissions = %#v, want %#v", got, want)
	}
}

func TestListPermissionsRejectsInvalidResponse(t *testing.T) {
	c := roleServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"permissions":`))
	})
	if _, err := c.ListPermissions(); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}
