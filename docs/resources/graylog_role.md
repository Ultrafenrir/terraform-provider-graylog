---
page_title: "graylog_role Resource - Graylog Terraform Provider"
subcategory: "Users & Security"
description: |-
  Creates and manages custom Graylog roles through the REST API, including on Graylog OSS installations whose UI does not expose custom-role creation.
---

# graylog_role (Resource)

Creates and manages a custom Graylog role through the supported REST API.

> **Important Graylog OSS feature:** the free Graylog UI does not expose a button for creating custom roles. The API does, and `graylog_role` makes that capability declarative, reviewable, importable, and reusable across installations.

The provider has live-tested role creation, update, read, import, and deletion on Graylog 5.2.12, 6.3.15, and 7.2.2.

## Example Usage

```hcl
resource "graylog_role" "operations" {
  name        = "Operations"
  description = "Operate inputs and search production streams"
  permissions = [
    "fieldnames:read",
    "inputs:changestate",
    "inputs:read",
    "messages:read",
    "searches:absolute",
    "searches:keyword",
    "searches:relative",
    "streams:read:${graylog_stream.production.id}",
  ]
}
```

Roles and object sharing are separate layers in modern Graylog. A role defines which actions a user may perform, while a `graylog_grant` gives the user access to a specific stream, dashboard, saved search, event definition, notification, or output. A user can therefore have the correct role and still not see an object until it is shared. See [`graylog_grant`](graylog_grant) for the capability and entity matrix.

`graylog_stream_permission` and `graylog_dashboard_permission` manage legacy entity-scoped permission strings inside a role. They remain available for installations and workflows that rely on those strings, but they do not manage modern Sharing/Grants state. Prefer `graylog_grant` for object visibility on current Graylog versions.

## Discover permissions from the live instance

Graylog publishes its permission catalog at `GET /api/system/permissions`. Installed plugins can add namespaces and actions, so the connected instance is always the source of truth. The provider exposes the same endpoint without requiring `curl`:

```hcl
data "graylog_permissions" "available" {}

output "available_role_permissions" {
  value = data.graylog_permissions.available.permissions
}
```

Graylog accepts and stores unknown permission strings without validation. An unknown string grants nothing, so a successful apply alone does not prove that a permission is effective. Use the data source above and verify the resulting user workflow.

The catalog can also contain permissions reserved for a plugin that is not installed. For example, clean Graylog OSS 5.2.12, 6.3.15, and 7.2.2 images all publish `search_filters:read`, `search_filters:edit`, and `search_filters:delete`, but expose no search-filter REST resource in Swagger/OpenAPI. CRUD requests return 404/405 because reusable search filters are implemented by the Enterprise plugin. A published permission therefore describes Graylog's authorization vocabulary; it does not prove that the corresponding feature is installed or licensed.

## Permission syntax and scope

- Global permission: `namespace:action`, for example `inputs:create`.
- Entity-scoped permission: `namespace:action:entity-id`, for example `streams:read:64f...`.
- Permission order is insignificant. Graylog stores permissions as a set.
- Actions do not automatically imply other actions. For example, an edit operation can also require the corresponding read permission in the UI or API workflow.
- Search access is cumulative: users commonly need message/search metadata permissions plus read access to at least one stream.

The matrix below was read from real OSS images on 2026-12-03. Actions shown are the Graylog 7.2.2 catalog; the availability column records differences observed on 5.2.12 and 6.3.15. Plugins and later releases may add permissions.

## Available permission matrix

| Namespace | Actions | Versions | What it controls |
|---|---|---|---|
| `api_browser` | `read` | 7.2+ | Access to the built-in REST API browser and API definitions. |
| `authhttpheaderconfig` | `read`, `edit` | 5.2+ | HTTP-header authentication configuration. |
| `authservicebackend` | `create`, `read`, `edit`, `delete` | 5.2+ | Authentication service backends such as LDAP and Active Directory. |
| `authserviceglobalconfig` | `read`, `edit` | 5.2+ | Cluster-wide authentication service selection and settings. |
| `authservicetestbackend` | `execute` | 5.2+ | Execute an authentication-backend connectivity/configuration test. |
| `aws` | `read` | 5.2+ | Read AWS integration configuration and metadata exposed by the bundled plugin. |
| `buffers` | `read` | 5.2+ | Read processing-buffer status. |
| `ca_clientcert` | `create`, `delete` | 6.3+ | Issue and revoke CA client certificates. |
| `capabilities` | `read` | 7.2+ | Read server capability information. |
| `catalog` | `list`, `resolve` | 5.2+ | List catalog entries and resolve catalog-defined content. |
| `clusterconfigentry` | `create`, `read`, `edit`, `delete` | 5.2+ | Manage individual cluster-configuration documents. |
| `clusterconfiguration` | `read` | 7.2+ | Read the cluster configuration overview. |
| `collector_activities` | `read` | 7.2+ | Read collector activity records. |
| `collector_enrollment_tokens` | `create`, `read`, `delete` | 7.2+ | Manage collector enrollment tokens. |
| `collector_fleets` | `create`, `read`, `edit`, `delete`, `assign_instance`, `delete_instance`, `source_create`, `source_edit`, `source_delete` | 7.2+ | Manage collector fleets, enrolled instances, and fleet sources. |
| `collectors_config` | `read`, `edit` | 7.2+ | Read and change global collector configuration. |
| `contentpack` | `create`, `read`, `delete` | 5.2+ | Install/read and remove content packs. |
| `dashboards` | `create`, `read`, `edit` | 5.2+ | Create dashboards and access/edit a dashboard globally or with a dashboard ID suffix. |
| `datanode` | `read`, `start`, `stop`, `restart`, `remove`, `reset`, `migration`, `opensearchproxy`, `restproxy` | 6.3+; `restart` observed in 7.2+ | Operate Graylog Data Nodes, migrations, and their proxy endpoints. |
| `decorators` | `create`, `read`, `edit` | 5.2+ | Manage message decorators. |
| `default-view` | `set` | 5.2+ | Set the default search/dashboard view. |
| `deflector` | `read`, `cycle` | 5.2+ | Inspect or manually cycle the active write index. |
| `eventdefinitions` | `create`, `read`, `edit`, `delete`, `execute` | 5.2+ | Manage and manually execute event definitions. |
| `eventnotifications` | `create`, `read`, `edit`, `delete` | 5.2+ | Manage event notification definitions. |
| `fieldnames` | `read` | 5.2+ | Read known field names used by search and field selectors. |
| `grantsoverview` | `read` | 5.2+ | Read the sharing/grants overview. |
| `graylog_ca` | `create`, `read` | 6.3+ | Create and inspect the Graylog certificate authority. |
| `indexercluster` | `read` | 5.2+ | Read search/indexer cluster health and information. |
| `indexranges` | `read`, `rebuild` | 5.2+ | Read or rebuild index range metadata. |
| `indexset_templates` | `create`, `read`, `edit`, `delete` | 6.3+ | Manage index-set templates. |
| `indexsets` | `create`, `read`, `edit`, `delete` | 5.2+ | Manage Graylog index sets. |
| `indices` | `read`, `changestate`, `delete`, `failures`, `reindex` | 5.2+; `reindex` observed in 7.2+ | Inspect indices, open/close or delete them, view indexing failures, and trigger reindexing. |
| `input_types` | `create` | 6.3+ | Create resources derived from registered input types. |
| `inputs` | `create`, `read`, `edit`, `terminate`, `changestate` | 5.2+ | Manage inputs and start/stop their runtime state. |
| `journal` | `read`, `edit` | 5.2+ | Read journal status and change journal settings. |
| `jvmstats` | `read` | 5.2+ | Read JVM runtime statistics. |
| `lbstatus` | `change` | 5.2+ | Change the node load-balancer status. |
| `licenseinfos` | `read` | 5.2+ | Read license information. It does not grant licensed features. |
| `loggers` | `read`, `edit`, `readsubsystem`, `editsubsystem` | 5.2+ | Inspect and change logger levels globally or by subsystem. |
| `loggersmessages` | `read` | 5.2+ | Read internal logger messages. |
| `lookuptables` | `create`, `read`, `edit`, `delete` | 5.2+ | Manage lookup tables, caches, and data adapters exposed by the lookup API. |
| `mappingprofiles` | `create`, `read`, `edit`, `delete` | 6.3+ | Manage reusable field-type mapping profiles. |
| `mcp_server` | `access` | 7.2+ | Access the Graylog MCP server endpoint. |
| `messagecount` | `read` | 5.2+ | Read cluster message-count statistics. |
| `messages` | `read`, `analyze` | 5.2+ | Read message data and run message analysis. Stream access can still restrict which messages are visible. |
| `metrics` | `read`, `readall`, `allkeys`, `readhistory` | 5.2+ | Read selected/all metrics, metric keys, and metric history. |
| `mongodb_nodes` | `read`, `changeprofiling` | 7.2+ | Inspect MongoDB nodes and change MongoDB profiling. |
| `node` | `shutdown` | 5.2+ | Shut down a Graylog node. |
| `notifications` | `read`, `delete` | 5.2+ | Read and dismiss system notifications. |
| `outputs` | `create`, `read`, `edit`, `terminate` | 5.2+ | Manage message outputs and terminate running outputs. |
| `pipeline` | `create`, `read`, `edit`, `delete` | 5.2+ | Manage processing pipelines. |
| `pipeline_connection` | `read`, `edit` | 5.2+ | Read and change pipeline-to-stream connections. |
| `pipeline_rule` | `create`, `read`, `edit`, `delete` | 5.2+ | Manage pipeline rules. |
| `processbuffer` | `dump` | 5.2+ | Dump the process buffer for diagnostics. |
| `processing` | `changestate` | 5.2+ | Pause or resume message processing. |
| `roles` | `create`, `read`, `edit`, `delete`, `assign` | 5.2+; `assign` observed in 7.2+ | Manage roles; `assign` controls assigning roles through the newer authorization APIs. |
| `search_filters` | `read`, `edit`, `delete` | Published in 5.2+; feature unavailable in tested OSS images | Enterprise reusable search filters. The permission constants remain visible in OSS, but no CRUD REST resource is registered without the Enterprise plugin. |
| `searches` | `absolute`, `keyword`, `relative` | 5.2+ | Run absolute-time, keyword, and relative-time searches. These do not bypass stream/message access. |
| `sidecar_collector_configurations` | `create`, `read`, `update`, `delete` | 5.2+ | Manage Sidecar collector configurations. |
| `sidecar_collectors` | `create`, `read`, `update`, `delete` | 5.2+ | Manage Sidecar collector definitions. |
| `sidecars` | `create`, `read`, `update`, `delete` | 5.2+ | Manage registered Sidecar instances. |
| `sources` | `read` | 5.2+ | Read source statistics. |
| `stream_outputs` | `create`, `read`, `delete` | 5.2+ | Attach, inspect, and detach outputs on streams. |
| `streams` | `create`, `read`, `edit`, `changestate` | 5.2+ | Manage streams and start/stop them. `read`/`edit` can be scoped with a stream ID. |
| `supportbundle` | `create`, `read` | 5.2+ | Generate and download support bundles. |
| `system` | `read` | 5.2+ | Read basic system and node information required by many UI pages. |
| `systemjobs` | `create`, `read`, `delete` | 5.2+ | Manage asynchronous system jobs. |
| `systemmessages` | `read` | 5.2+ | Read Graylog system messages. |
| `threads` | `dump` | 5.2+ | Create a JVM thread dump. |
| `throughput` | `read` | 5.2+ | Read throughput statistics. |
| `typemappings` | `create`, `read`, `edit`, `delete` | 6.3+ | Manage field type mappings. |
| `urlallowlist` | `read`, `write` | 7.2+ | Read and update the URL allowlist. Named `urlwhitelist` on the tested 5.2 and 6.3 images. |
| `urlwhitelist` | `read`, `write` | 5.2–6.3 | Legacy name for URL allowlist management; use the live catalog when targeting multiple major versions. |
| `users` | `create`, `read`, `list`, `edit`, `passwordchange`, `permissionsedit`, `rolesedit`, `tokencreate`, `tokenlist`, `tokenremove` | 5.2+ | Manage users, passwords, direct permissions, role assignments, and API tokens. |
| `view` | `create`, `read`, `edit`, `delete` | 5.2+; `create` observed in 6.3+ | Manage search/dashboard views. Object-level sharing may also be required. |

## Argument Reference

- `name` (String, Required) — Immutable role name.
- `description` (String, Optional) — Role description.
- `permissions` (List of String, Optional) — Unique permissions in one of the supported formats above. Unknown namespaces and actions are intentionally not rejected because plugins can extend the live catalog.

## Attributes Reference

- `id` (String) — Terraform identifier, equal to `name` for backward compatibility.
- `role_id` (String) — Mongo ID of the role. Pass this wherever an API wants a role identifier, especially `graylog_auth_backend.default_roles`. That API accepts a name without complaint but authentication then fails.
- `read_only` (Boolean) — Whether this is a built-in system role that cannot be modified.

## Import

Import a role by name:

```shell
terraform import graylog_role.operations Operations
```
