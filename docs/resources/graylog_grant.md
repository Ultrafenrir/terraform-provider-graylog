---
page_title: "graylog_grant Resource - Graylog Terraform Provider"
subcategory: "Users & Security"
description: |-
  Shares a specific Graylog entity with a user, team, or Everyone through the Authorization Grants API.
---

# graylog_grant (Resource)

Shares one Graylog entity with one recipient through the modern Sharing/Grants authorization model.

> **Roles and grants solve different halves of authorization.** A role defines which actions a user may perform. A grant determines which specific stream, dashboard, saved search, event definition, notification, or output the user may access. In modern Graylog a user can have the correct role permissions and still not see an entity until it is shared with that user (or with Everyone).

The provider has live-tested grant create, read, update, import, and delete on unlicensed Graylog OSS 5.2.12, 6.3.15, and 7.2.2, plus external-deletion recovery on 7.2.2. A behavioral probe on 7.2.2 also verified that a Reader could not read a newly created private stream before the grant and could read it immediately after a `view` grant. Sharing with individual users and with `Everyone` works in OSS. Sharing with a Graylog team requires Enterprise because Teams are an Enterprise feature.

## Example Usage

Give a user the general ability to search messages and access to one specific stream:

```hcl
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
```

Share a dashboard with every authenticated user:

```hcl
resource "graylog_grant" "operations_dashboard" {
  entity_type  = "dashboard"
  entity_id    = graylog_dashboard.operations.id
  grantee_type = "builtin-team"
  grantee_id   = "everyone"
  capability   = "view"
}
```

Share an entity with an Enterprise team by its Graylog team ID:

```hcl
resource "graylog_grant" "security_owners" {
  entity_type  = "stream"
  entity_id    = graylog_stream.security.id
  grantee_type = "team"
  grantee_id   = var.security_team_id
  capability   = "own"
}
```

## Capability matrix

The sharing levels below were returned by the real `/authz/shares/entities/{entityGRN}/prepare` API on all three tested OSS versions.

| Capability | Graylog UI label | What it grants on the selected entity |
|---|---|---|
| `view` | Viewer | Use or view the entity without changing it. |
| `manage` | Manager | Everything in `view`, plus edit and operational actions supported by that entity type. On the tested 7.2.2 server it does not include delete or changing sharing. |
| `own` | Owner | Everything in `manage`, plus `entity:own`, the ability to change sharing, and delete/terminate actions where the entity type defines them. |

These are object-level capabilities, not replacements for global role permissions. For example, a stream `view` grant does not itself provide all global message-search permissions; the user still needs suitable role permissions such as `messages:read` and the relevant `searches:*` actions.

Graylog translates each capability into entity-scoped permission strings. This is the exact mapping returned by `/api/authz/capabilities` on the live Graylog OSS 7.2.2 test instance:

| Entity | `view` | `manage` | Additional permissions in `own` |
|---|---|---|---|
| `stream` | `streams:read` | `streams:read`, `streams:edit`, `streams:changestate` | `entity:own` |
| `dashboard` | `dashboards:read`, `view:read` | adds `dashboards:edit`, `view:edit` | adds `entity:own`, `view:delete` |
| `search` | `view:read` | adds `view:edit` | adds `entity:own`, `view:delete` |
| `event_definition` | `eventdefinitions:read` | adds `eventdefinitions:edit`, `eventdefinitions:execute` | adds `entity:own`, `eventdefinitions:delete` |
| `notification` | `eventnotifications:read` | adds `eventnotifications:edit` | adds `entity:own`, `eventnotifications:delete` |
| `output` | `outputs:read` | adds `outputs:edit` | adds `entity:own`, `outputs:terminate` |
| `search_filter` | `search_filters:read` | adds `search_filters:edit` | adds `entity:own`, `search_filters:delete` |
| `user` | `users:read` | adds `users:edit`, `users:rolesedit` | adds `entity:own` |

This mapping is version- and plugin-dependent. Graylog 5.2.12 and 6.3.15 expose the same three sharing levels through each entity's `prepare` endpoint but do not expose the global `/authz/capabilities` endpoint. The table therefore describes the observed 7.2.2 translation, not a provider-side hard-coded policy.

## Entity types

Graylog uses GRNs (`grn::::<type>:<id>`) to identify shareable objects. The provider constructs the GRN from `entity_type` and `entity_id`. Graylog 7.2.2 advertised capability mappings for the following core types; installed plugins may add more:

| `entity_type` | Entity |
|---|---|
| `stream` | Stream and the messages visible through it. |
| `dashboard` | Dashboard view. |
| `search` | Saved search view. |
| `event_definition` | Event definition. |
| `notification` | Event notification. |
| `output` | Message output. |
| `search_filter` | Reusable search filter. This entity type is advertised by core authorization code, but the tested OSS images expose no CRUD API for the underlying Enterprise feature. |
| `user` | User entity where supported by the calling Graylog workflow; this is not user-account administration. |

The Sharing API is generic, so the provider intentionally does not hard-code this list. A plugin-defined entity type can be used if the connected Graylog instance registers it. The server remains the source of truth.

## Recipient types

| `grantee_type` | `grantee_id` | Availability |
|---|---|---|
| `user` | Username or 24-character Graylog user object ID. Usernames are resolved to object IDs automatically. | Graylog OSS and Enterprise. |
| `builtin-team` | `everyone` | Graylog OSS and Enterprise. Grants access to every authenticated user. |
| `team` | Graylog team ID. | Enterprise only because Teams are an Enterprise feature. |

## Argument Reference

- `entity_type` (String, Required, Forces replacement) — Entity GRN type, such as `stream`, `dashboard`, or `event_definition`.
- `entity_id` (String, Required, Forces replacement) — Graylog ID of the entity.
- `grantee_type` (String, Required, Forces replacement) — `user`, `builtin-team`, or `team`.
- `grantee_id` (String, Required, Forces replacement) — Username/object ID, `everyone`, or a team ID depending on `grantee_type`.
- `capability` (String, Required) — `view`, `manage`, or `own`. Changes are applied in place.

## Attribute Reference

- `id` — Synthetic ID in `<entity_grn>|<grantee_grn>` format.
- `entity_grn` — Full entity GRN sent to Graylog.
- `grantee_grn` — Resolved recipient GRN sent to Graylog.
- `grant_id` — Server-side Graylog grant GRN.

## Safe coexistence with manual sharing

Graylog does not expose single-grant CRUD. Its API replaces the complete sharing map for an entity in one request. The provider therefore reads the current active shares, changes only this resource's recipient, and writes the merged map back. Other Terraform grants and grants created manually in the UI are preserved. Concurrent `graylog_grant` resources for the same entity are serialized inside the provider so they cannot overwrite one another during one apply.

Deleting the resource removes only its recipient. If the grant or entity is deleted outside Terraform, the next refresh removes the Terraform resource from state so it can be recreated.

## Import

Import with the entity GRN and grantee GRN separated by `|`:

```shell
terraform import graylog_grant.alice_production \
  'grn::::stream:64f123456789abcdef012345|grn::::user:64fabcdef012345678901234'
```

An imported user grant stores the stable Graylog object ID in `grantee_id`. A configuration may instead use the username; replacing that imported value with the username changes only Terraform identity resolution, not the existing server-side recipient.
