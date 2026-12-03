resource "graylog_role" "analyst" {
  name        = "Production Analyst"
  description = "Can search messages in explicitly shared streams"
  permissions = [
    "fieldnames:read",
    "messages:read",
    "searches:absolute",
    "searches:keyword",
    "searches:relative",
  ]
}

resource "graylog_user" "alice" {
  username  = "alice"
  full_name = "Alice Analyst"
  email     = "alice@example.com"
  password  = var.alice_initial_password
  roles     = ["Reader", graylog_role.analyst.name]
}

resource "graylog_grant" "alice_production" {
  entity_type  = "stream"
  entity_id    = graylog_stream.production.id
  grantee_type = "user"
  grantee_id   = graylog_user.alice.username
  capability   = "view"
}
