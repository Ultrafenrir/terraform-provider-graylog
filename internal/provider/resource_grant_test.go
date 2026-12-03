package provider

import (
	"testing"

	"github.com/Ultrafenrir/terraform-provider-graylog/internal/client"
)

func TestGrantGRNRoundTrip(t *testing.T) {
	grn := makeGRN("user", "local:admin")
	kind, id, ok := splitGRN(grn)
	if !ok || kind != "user" || id != "local:admin" {
		t.Fatalf("splitGRN(%q) = %q, %q, %v", grn, kind, id, ok)
	}
}

func TestFindActiveShare(t *testing.T) {
	want := client.ActiveShare{Grant: "grn::::grant:g2", Grantee: "grn::::user:u2", Capability: "own"}
	got, ok := findActiveShare([]client.ActiveShare{
		{Grant: "grn::::grant:g1", Grantee: "grn::::user:u1", Capability: "view"},
		want,
	}, want.Grantee)
	if !ok || got != want {
		t.Fatalf("findActiveShare() = %+v, %v; want %+v, true", got, ok, want)
	}
}

func TestGrantSyntheticID(t *testing.T) {
	entity := "grn::::stream:stream-id"
	grantee := "grn::::builtin-team:everyone"
	if got := grantSyntheticID(entity, grantee); got != entity+"|"+grantee {
		t.Fatalf("grantSyntheticID() = %q", got)
	}
}
