//go:build acceptance

package provider

import (
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/Ultrafenrir/terraform-provider-graylog/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccRole_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(state *terraform.State) error {
			for _, role := range state.RootModule().Resources {
				if role.Type != "graylog_role" || role.Primary == nil {
					continue
				}
				if _, err := testAccClient().GetRole(role.Primary.ID); !errors.Is(err, client.ErrNotFound) {
					return fmt.Errorf("role %q still exists after destroy: %v", role.Primary.ID, err)
				}
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig() + `
resource "graylog_role" "r" {
  name        = "tf-acc-role"
  description = "acc role"
  permissions = ["dashboards:read", "indices:read"]
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("graylog_role.r", "id"),
					testAccCheckLiveResourceExists("graylog_role.r", "role"),
					resource.TestCheckResourceAttr("graylog_role.r", "name", "tf-acc-role"),
					testAccCheckLiveRole("graylog_role.r", "acc role", "dashboards:read", "indices:read"),
				),
			},
			{
				Config: testAccProviderConfig() + `
resource "graylog_role" "r" {
  name        = "tf-acc-role"
  description = "updated acc role"
  permissions = ["roles:read", "streams:create"]
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("graylog_role.r", "description", "updated acc role"),
					testAccCheckLiveRole("graylog_role.r", "updated acc role", "roles:read", "streams:create"),
				),
			},
			{
				Config: testAccProviderConfig() + `
resource "graylog_role" "r" {
  name        = "tf-acc-role"
  description = "updated acc role"
  permissions = ["roles:read", "streams:create"]
}
`,
				PlanOnly: true,
			},
			{
				ResourceName:            "graylog_role.r",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"permissions"},
			},
		},
	})
}

func testAccCheckLiveRole(resourceName, description string, permissions ...string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		roleState := state.RootModule().Resources[resourceName]
		if roleState == nil || roleState.Primary == nil {
			return fmt.Errorf("role %s is missing from Terraform state", resourceName)
		}
		role, err := testAccClient().GetRole(roleState.Primary.Attributes["name"])
		if err != nil {
			return err
		}
		if role.Description != description {
			return fmt.Errorf("live role description = %q, want %q", role.Description, description)
		}
		got := make(map[string]bool, len(role.Permissions))
		for _, permission := range role.Permissions {
			got[permission] = true
		}
		if len(got) != len(permissions) {
			return fmt.Errorf("live role permissions = %v, want %v", role.Permissions, permissions)
		}
		for _, permission := range permissions {
			if !got[permission] {
				return fmt.Errorf("live role permissions = %v, missing %q", role.Permissions, permission)
			}
		}
		return nil
	}
}

// A managed role exposes the same identifier without needing the data source.
func TestAccRole_exposesRoleID(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig() + `
resource "graylog_role" "acc" {
  name        = "tf-acc-role-id"
  description = "created by the test suite"
  permissions = ["streams:read"]
}
`,
				Check: resource.ComposeTestCheckFunc(
					// id stays the name for backward compatibility...
					resource.TestCheckResourceAttr("graylog_role.acc", "id", "tf-acc-role-id"),
					// ...and role_id is the identifier the APIs want.
					resource.TestMatchResourceAttr("graylog_role.acc", "role_id", regexp.MustCompile(`^[0-9a-f]{24}$`)),
				),
			},
			{
				Config: testAccProviderConfig() + `
resource "graylog_role" "acc" {
  name        = "tf-acc-role-id"
  description = "created by the test suite"
  permissions = ["streams:read"]
}
`,
				PlanOnly: true,
			},
		},
	})
}
