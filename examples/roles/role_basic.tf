# Graylog OSS does not expose custom-role creation in its UI. This resource
# uses Graylog's supported REST API to manage the role declaratively.
resource "graylog_role" "operations" {
  name        = "Operations"
  description = "Operations role managed by Terraform"
  permissions = [
    "fieldnames:read",
    "inputs:read",
    "messages:read",
    "searches:relative",
  ]
}

# Inspect the exact catalog published by this Graylog version and its plugins.
data "graylog_permissions" "available" {}
