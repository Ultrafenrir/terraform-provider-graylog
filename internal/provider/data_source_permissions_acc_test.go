//go:build acceptance

package provider

import (
	"errors"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccPermissionsDataSource_liveCatalog(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: testAccProviderConfig() + `
data "graylog_permissions" "available" {}
`,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckTypeSetElemAttr("data.graylog_permissions.available", "permissions.*", "roles:create"),
				resource.TestCheckResourceAttrWith("data.graylog_permissions.available", "permissions.#", func(value string) error {
					count, err := strconv.Atoi(value)
					if err != nil {
						return err
					}
					if count < 40 {
						return errors.New("live Graylog returned an unexpectedly small permission catalog")
					}
					return nil
				}),
			),
		}},
	})
}
