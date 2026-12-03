---
page_title: "graylog_permissions Data Source - Graylog Terraform Provider"
subcategory: "Users & Security"
description: |-
  Reads every permission namespace and action published by the connected Graylog instance.
---

# graylog_permissions (Data Source)

Reads the live permission catalog from `GET /api/system/permissions`. Use it to inspect permissions before creating a custom `graylog_role`. The result includes namespaces and actions contributed by installed plugins.

> A published permission does not guarantee that its feature is installed or licensed. Graylog core can publish permission constants for resources supplied by another plugin. In clean Graylog OSS 5.2.12, 6.3.15, and 7.2.2 images, `search_filters:*` is published even though the reusable search-filter REST resource is absent and CRUD requests return 404/405.

```hcl
data "graylog_permissions" "available" {}

output "available_role_permissions" {
  value = data.graylog_permissions.available.permissions
}

output "permission_namespaces" {
  value = data.graylog_permissions.available.namespaces
}
```

## Attributes Reference

- `permissions` (Set of String) — Flattened `namespace:action` strings published by the connected instance.
- `namespaces` (List of Object) — Namespaces in alphabetical order.
  - `namespace` (String) — Permission namespace.
  - `actions` (Set of String) — Actions published for the namespace.

Entity-specific strings such as `streams:read:<stream-id>` are constructed from a published base permission and the target entity ID; they are not returned as separate catalog entries.
