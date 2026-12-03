//go:build acceptance

package provider

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/Ultrafenrir/terraform-provider-graylog/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccGrant_userAndEveryone(t *testing.T) {
	suffix := time.Now().UnixNano()
	username := fmt.Sprintf("acc-grant-%d", suffix)
	streamTitle := fmt.Sprintf("acc-grant-%d", suffix)
	var entityGRN, userGranteeGRN string
	config := func(capability string, includeGrants bool) string {
		grants := ""
		if includeGrants {
			grants = fmt.Sprintf(`
resource "graylog_grant" "user" {
  entity_type  = "stream"
  entity_id    = graylog_stream.grant.id
  grantee_type = "user"
  grantee_id   = graylog_user.grant.username
  capability   = %q
}

resource "graylog_grant" "everyone" {
  entity_type  = "stream"
  entity_id    = graylog_stream.grant.id
  grantee_type = "builtin-team"
  grantee_id   = "everyone"
  capability   = "view"
}
`, capability)
		}
		return testAccProviderConfig() + fmt.Sprintf(`
data "graylog_index_set_default" "this" {}

resource "graylog_stream" "grant" {
  title        = %q
  description  = "Acceptance test entity for Authorization Grants"
  index_set_id = data.graylog_index_set_default.this.id
}

resource "graylog_user" "grant" {
  username  = %q
  full_name = "Grant Acceptance"
  email     = "grant-acceptance@example.invalid"
  roles     = ["Reader"]
  password  = "ChangeMe123!"
}
%s
`, streamTitle, username, grants)
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("view", false),
				Check:  testAccCheckUserStreamAccess(username, "ChangeMe123!", "graylog_stream.grant", false),
			},
			{
				Config: config("view", true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("graylog_grant.user", "capability", "view"),
					resource.TestMatchResourceAttr("graylog_grant.user", "grant_id", regexp.MustCompile(`^grn::::grant:`)),
					resource.TestMatchResourceAttr("graylog_grant.user", "grantee_grn", regexp.MustCompile(`^grn::::user:[0-9a-f]{24}$`)),
					resource.TestCheckResourceAttr("graylog_grant.everyone", "grantee_grn", "grn::::builtin-team:everyone"),
					resource.TestCheckResourceAttr("graylog_grant.everyone", "capability", "view"),
					testAccCheckLiveGrant("graylog_grant.user", "view"),
					testAccCheckLiveGrant("graylog_grant.everyone", "view"),
					testAccCheckUserStreamAccess(username, "ChangeMe123!", "graylog_stream.grant", true),
				),
			},
			{
				Config: config("manage", true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("graylog_grant.user", "capability", "manage"),
					resource.TestCheckResourceAttr("graylog_grant.everyone", "capability", "view"),
					testAccCheckLiveGrant("graylog_grant.user", "manage"),
					testAccCheckLiveGrant("graylog_grant.everyone", "view"),
					func(state *terraform.State) error {
						grantState := state.RootModule().Resources["graylog_grant.user"]
						if grantState == nil || grantState.Primary == nil {
							return fmt.Errorf("user grant is missing from Terraform state")
						}
						entityGRN = grantState.Primary.Attributes["entity_grn"]
						userGranteeGRN = grantState.Primary.Attributes["grantee_grn"]
						return nil
					},
				),
			},
			{
				PreConfig: func() {
					shares, err := testAccClient().PrepareEntityShares(entityGRN)
					if err != nil {
						t.Fatalf("read grants before external deletion: %v", err)
					}
					capabilities := make(map[string]string, len(shares.ActiveShares))
					for _, share := range shares.ActiveShares {
						capabilities[share.Grantee] = share.Capability
					}
					delete(capabilities, userGranteeGRN)
					_, err = testAccClient().UpdateEntityShares(entityGRN, capabilities)
					if err != nil {
						t.Fatalf("delete user grant outside Terraform: %v", err)
					}
				},
				Config: config("manage", true),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("graylog_grant.user", plancheck.ResourceActionCreate),
					plancheck.ExpectResourceAction("graylog_grant.everyone", plancheck.ResourceActionNoop),
				}},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckLiveGrant("graylog_grant.user", "manage"),
					testAccCheckLiveGrant("graylog_grant.everyone", "view"),
				),
			},
			{
				ResourceName:            "graylog_grant.user",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"grantee_id"},
			},
		},
	})
}

func testAccCheckUserStreamAccess(username, password, streamResource string, wantAccess bool) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		streamState := state.RootModule().Resources[streamResource]
		if streamState == nil || streamState.Primary == nil {
			return fmt.Errorf("stream %s is missing from Terraform state", streamResource)
		}
		token := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		userClient := client.New(os.Getenv("URL"), token)
		_, err := userClient.GetStream(streamState.Primary.ID)
		if wantAccess {
			if err != nil {
				return fmt.Errorf("user %q cannot read granted stream %q: %w", username, streamState.Primary.ID, err)
			}
			return nil
		}
		if err == nil {
			return fmt.Errorf("user %q can read unshared stream %q", username, streamState.Primary.ID)
		}
		var graylogErr *client.GraylogError
		if errors.As(err, &graylogErr) && (graylogErr.Status == 403 || graylogErr.Status == 404) {
			return nil
		}
		return fmt.Errorf("checking access to unshared stream returned an unexpected error: %w", err)
	}
}

func testAccCheckLiveGrant(resourceName, capability string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		grantState := state.RootModule().Resources[resourceName]
		if grantState == nil || grantState.Primary == nil {
			return fmt.Errorf("grant %s is missing from Terraform state", resourceName)
		}
		entityGRN := grantState.Primary.Attributes["entity_grn"]
		granteeGRN := grantState.Primary.Attributes["grantee_grn"]
		shares, err := testAccClient().PrepareEntityShares(entityGRN)
		if err != nil {
			return fmt.Errorf("read live shares for %s: %w", entityGRN, err)
		}
		share, ok := findActiveShare(shares.ActiveShares, granteeGRN)
		if !ok {
			return fmt.Errorf("live entity %s has no grant for %s", entityGRN, granteeGRN)
		}
		if share.Capability != capability {
			return fmt.Errorf("live grant capability = %q, want %q", share.Capability, capability)
		}
		return nil
	}
}
