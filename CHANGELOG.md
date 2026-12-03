# Changelog

## Unreleased

- Added `graylog_grant` for modern Graylog Sharing/Grants. It gives a user, Enterprise team, or Everyone `view`, `manage`, or `own` access to a specific GRN entity while roles continue to define the actions a user may perform. Because Graylog replaces an entity's complete sharing map instead of exposing single-grant CRUD, the provider performs a serialized read-modify-write and preserves grants managed manually or by other Terraform resources. Includes import, drift/external-deletion handling, documentation of the role-vs-grant model and capability/entity matrices, and live user/Everyone CRUD coverage on unlicensed Graylog OSS 5.2.12, 6.3.15, and 7.2.2.
- `graylog_role`: documented custom-role creation as a key Graylog OSS feature because the free UI does not expose a creation button even though the REST API supports it. Added the full permission matrix observed on live Graylog 5.2.12, 6.3.15, and 7.2.2 images, format validation that remains open to plugin-defined permissions, external-deletion handling, and live create/update/delete acceptance coverage. Added the `graylog_permissions` data source for runtime discovery through `/system/permissions`; this matters because Graylog accepts and stores unknown permission strings without making them effective, and even publishes some Enterprise-plugin permissions such as `search_filters:*` when their REST resource is absent. The Compose harness now rebuilds its OpenSearch image when the matrix changes versions instead of reusing an incompatible image tag.
- `graylog_index_set`: added optional `data_tiering` JSON configuration for hot-only Data Tiering and `use_legacy_rotation` mode selection (Graylog 6+). Tiering updates are in place, refresh detects managed lifetime changes, and import adopts existing tiering. Updates preserve the full server tiering document when these settings are unmanaged, including explicit `false` mode selection on PUT. Existing Graylog 5 configurations continue to omit these fields.
- Added `graylog_index_set_field_type_profile` with CRUD, ID import, typed field mappings, and drift/external-deletion handling. Added optional `graylog_index_set.field_type_profile`: a profile ID attaches or switches, `""` detaches, and omission preserves unmanaged bindings on unrelated updates. Profile/binding changes never rotate indices. Graylog deletes in-use profiles by detaching all index sets, including sets outside Terraform; this behavior is documented and tested on Graylog 7.2.2. Existing index-set state remains compatible.

- `graylog_index_set`: added explicit support and documentation for Graylog 5.1+'s `TimeBasedSizeOptimizingStrategy` with `index_lifetime_min` and `index_lifetime_max` configuration. The compatibility matrix now runs the strategy test without skips on the latest stable patch releases for each supported major line: Graylog 5.2.12, 6.3.15, and 7.1.9.
- `graylog_index_set`: creation now waits for Graylog's own index-set initializer to make the deflector healthy and point it to a concrete write index before returning. The provider does not issue manual cycle requests, avoiding races and duplicate allocation work with Graylog's background initializer. Acceptance coverage creates eight index-set/stream pairs concurrently, verifies every live deflector, and confirms that every live stream points to its paired index set.
- `graylog_user`: an explicit `disabled = true` is now applied through Graylog's status endpoint during creation, eliminating the one-time `false -> true` diff on the next apply.
- Acceptance tests now verify created resources with independent live Graylog/OpenSearch API reads instead of relying only on Terraform state. Live-suite guard tests reject HTTP mocks, and acceptance steps no longer allow non-empty refresh plans.
- The 5→6→7 migration harness now rejects every planned delete or replacement before apply and fails if apply enters a destroy phase. Its misleading final `terraform destroy` was removed; cleanup now only removes the isolated Docker stack and volumes.
- `graylog_stream_output_binding`: fixed the Graylog 5/6/7 attach request contract (`POST /streams/{id}/outputs` with an `outputs` array) and enabled its acceptance test by default.
- `graylog_alert` and `graylog_event_notification`: server-added defaults in polymorphic JSON configuration are projected out of state, including defaults inside array elements, preventing perpetual post-create diffs.

### Added
- **`graylog_role` data source** and a **`role_id` attribute on the `graylog_role` resource**: both expose the role's Mongo id, which several APIs require and which nothing else in the provider could produce — `graylog_role.id` is the role *name*, and the name-keyed `/roles/{name}` endpoint does not return an id at all.

  This makes `graylog_auth_backend.default_roles` usable. That field takes ids; given names it is accepted with `200`, stored verbatim, and then every login fails with `Authentication service unavailable`, so the misconfiguration surfaces far from its cause. Verified end to end against a live directory: a backend whose `default_roles` carry names breaks authentication outright, while the same backend built from ids logs the user in and grants exactly the expected roles.

  The lookup filters on an exact name, because `/authz/roles` searches by substring — a search for `Reader` also returns `API Browser Reader`, and taking the first hit would bind the wrong role.

  `graylog_role.id` keeps its existing meaning so no state migration is needed.

  Behaviour change for the existing `graylog_role` resource: create, refresh and update now resolve `role_id` through `/authz/roles` and **fail** if that lookup fails, instead of silently writing a null that would only surface later as a broken `default_roles`. The lookup needs the same `roles:read` permission the resource already required, so no new permission is involved.

- **`graylog_auth_backend` and `graylog_auth_backend_activation`**: new resources for authentication service backends (LDAP and Active Directory) via `/system/authentication/services/{backends,configuration}`. The existing `graylog_ldap_setting` targets the pre-4.0 `/system/ldap/settings` endpoint, which modern Graylog no longer serves, so directory authentication previously had to be configured by hand or by an out-of-band script. `graylog_ldap_setting` is now deprecated in favour of these; it still works and is not scheduled for removal.

  Defining a backend and activating it are separate settings in Graylog, so they are separate resources. The activation is a cluster-wide singleton with the fixed ID `active`; destroying it returns the cluster to local authentication and leaves the backend in place.

  **`system_user_password` is a top-level attribute, not part of `config_json`.** Graylog stores it and reports back `{"is_set": true}` rather than the value, so it can never be refreshed — modelling it as its own `Optional`+`Sensitive` attribute puts that in the schema instead of hiding it in a JSON blob. It is merged into the API document on create and update, and leaving it unset keeps whatever password is already stored, which is what makes an imported backend manageable. Setting it inside `config_json` is rejected, since two sources of truth for one field would silently disagree, and so is an empty string — omitting the attribute is how you say "keep the stored one".

  Backend configuration is otherwise polymorphic (`ldap` vs `active-directory`), so it stays as `config_json` with the `type` discriminator inside. Server-side additions such as `email_attributes` are projected out of drift detection; on import, where there is no prior document to project against, the server's configuration is adopted whole (minus the password) so that the attribute is usable rather than empty.

  Every single-backend response is wrapped in a `{"backend": {...}}` envelope; decoding it as a bare struct yields an empty backend and no error, so it is unwrapped explicitly. Update sends the ID in the body as well as the path, and reads it from state rather than the plan. The activation endpoint only accepts `POST` — `PUT` answers 405. `default_roles` is a set rather than a list, because Graylog does not guarantee the order it returns them in. Destroying an activation reads the current selection first and only clears it when it is still the one that resource set, so it cannot take down a backend something else activated in the meantime.

- **`graylog_cluster_config`**: new resource wrapping `/system/cluster_config/{class}`, Graylog's store of cluster-wide settings keyed by the fully qualified name of the class that reads them. Many of those settings have no dedicated API, so they previously had to be driven by out-of-band `curl` calls from a `null_resource` provisioner; a single generic resource covers all of them. `class` forces replacement (a different class is a different document) and `Delete` removes the stored document, which returns the class to the default compiled into the server.

  Whole-document semantics, verified live: Graylog deserializes the body into the target class and **rejects incomplete documents** (`Couldn't parse cluster configuration ... Null <field>`), so this is a replace and never a patch. For the classes probed, the server stores what it is given verbatim; state keeps the practitioner's document rather than the server echo — the failure mode that produced the `graylog_input`/extractors "Update ran on every single apply" bug in v0.5.0. `Read` compares canonical JSON and only adopts the server document when it actually differs, so formatting and key order never cause a diff. An integration test asserts that verbatim round-trip for the probe classes on every supported major version. Classes with encrypted fields, such as `GeoIpResolverConfig`, are not verbatim — see the Fixed entry below.

  Not-found handling covers all three server behaviors observed on 5.x/6.x/7.x: `204` for a known class with nothing stored, `404` for a class that cannot be resolved, and `400` for a class outside the server's `safe_classes` allowlist. The first two map to `ErrNotFound` so the resource leaves state cleanly; `Delete` treats an already-absent document as success.
- **`graylog_lookup_cache`, `graylog_lookup_adapter`, `graylog_lookup_table`**: new resources covering `/system/lookup/{caches,adapters,tables}`. Lookup tables are what pipeline rules resolve with `lookup()`/`lookup_value()`, so until now a pipeline rule could be managed by Terraform while the table it depends on had to be clicked together in the UI or bootstrapped by a script — an apply that succeeded while the rule silently enriched nothing.

  Cache and adapter configuration is polymorphic (dozens of types, each with its own field set), so it is expressed as `config_json` with the `type` discriminator inside; the table has a fixed shape and gets typed attributes. Adapter `config_json` is marked sensitive, since adapter configurations routinely carry credentials.

  **Server-side defaults are projected out of drift detection.** Graylog materializes the defaults of the chosen type when it stores a configuration — submitting five keys to a `guava_cache` reads back nine, the extra four being nulls the practitioner never wrote. Comparing the full echo would report a difference on every plan forever, the same class of failure as the v0.5.0 `graylog_input`/extractors bug. `Read` therefore narrows the echo to the keys actually under management before comparing; a managed key that changes server-side is still reported. Acceptance tests assert an empty plan after create and after update.

  **The tables endpoint returns a paginated envelope even when addressed by ID**, unlike the cache and adapter endpoints which return the object directly. Decoding it as a bare object yields a zero-valued struct and no error, so `GetLookupTable` unwraps it explicitly and treats an empty envelope as not-found.

  **Update sends the ID in the body as well as the path** — Graylog rejects a mismatch with `URL parameter does not match parameter in request body` — and reads that ID from state rather than the plan, the bug that produced 405s in v0.3.5 and v0.5.0. The Terraform ID is the Mongo ID rather than the name, so renaming is an in-place update instead of a cascading replace; import accepts either and stores the resolved ID.

  Graylog refuses to delete a cache or adapter that a table still references, so no pre-delete usage scan is needed: referencing resource attributes gives Terraform the ordering, and the server guards the rest.

### Fixed
- **`graylog_cluster_config`: perpetual diff on classes that do not store the document verbatim.** `Read` compared the whole server echo against `config_json`, which converges only when Graylog stores exactly what it was given. `org.graylog.plugins.map.config.GeoIpResolverConfig` on 7.1.5 does not: a seven-key document reads back with eight more (`azure_cloud`, `use_s3`, `pull_from_cloud`, `gcs_project_id`, `azure_account`, `azure_container`, `azure_endpoint`, and the `EncryptedValue` sentinel `azure_account_key: {"is_set": false}`), so every plan proposed removing them. The echo cannot even be written back — a `PUT` of it verbatim answers `400 Couldn't deserialize value: {"is_set":false} (set_value must be a string and cannot be missing)` — so no writable document could ever equal what `Read` compared against. `Read` now projects the server document onto the keys present in state before comparing, the same approach `graylog_lookup_cache`/`graylog_lookup_adapter` already use: server-materialized defaults are ignored, a managed key changed server-side is still reported. Import, which has no document to project against, still adopts the whole server document, minus `{"is_set": ...}` sentinels, so what lands in state is something that can be applied. Verified live on 7.1.5: empty plan with the practitioner's document, an API-side `enabled: false` still detected, clean destroy. The "stores verbatim" statement in the `graylog_cluster_config` entry above holds for the classes the integration test probes, not for every class.
- **`graylog_input` extractors (#18)**: replaced the remaining troubleshooting example that still used the removed `extractors = jsonencode(...)` shape and the invalid `type` field with the structured `extractor` block and `extractor_type`. Extractors without converter blocks now explicitly default to a non-nil empty converter list before reaching the client; added a wire-format regression test proving create requests contain `"extractor_type"` and `"converters": []` (never `"type"` or `null`).
- **CRITICAL**: `graylog_index_set`: any change to a resource with an unconfigured `shards`/`replicas`/`index_analyzer`/`field_type_refresh_interval`/`index_optimization_max_num_segments`/`index_optimization_disabled`/`default` (i.e. left to Graylog's default) forced a full **destroy-and-recreate**, even for something as unrelated as changing `title` or `description`. Root cause: these are `Optional`+`Computed` attributes with no `UseStateForUnknown` plan modifier — Terraform's plan logic makes any Computed attribute without that modifier go Unknown as soon as *anything else* on the resource changes, and `shards`/`index_analyzer` had `RequiresReplace` (see below), turning that spurious Unknown into a full replace. Reported from a live v0.5.0 deployment as `shards = 4 -> 6 # forces replacement` and `index_analyzer = "standard" # forces replacement`, the latter followed by `Error: Error deleting index set — resource not found` on the next run (a stale/already-replaced ID getting deleted again). Added `UseStateForUnknown` to all of these attributes; this is now a plain in-place update.
- **Corrects a v0.5.0 regression**: v0.5.0 added `RequiresReplace` to `shards` and `index_analyzer`, reasoning they were "immutable after creation like `index_prefix`" — this was wrong. Unlike `index_prefix` (which determines physical index naming and genuinely can't change without recreating), `shards`/`index_analyzer` in a Graylog index set only affect indices Graylog rotates to *in the future*; they never require recreating an index set that already holds data. `shards` is now a normal, freely-updatable field (no `RequiresReplace`). Per explicit request, `index_analyzer` is now **Computed-only** (`Optional` removed) — this provider no longer allows setting or changing it at all; attempting to set it in config is rejected outright ("Invalid Configuration for Read-Only Attribute") rather than risking another destructive-replace footgun. `index_prefix` remains the *only* attribute that forces replacement — an index set holds data, and nothing except renaming should ever recreate it.
- `graylog_index_set`: `Delete` now treats "already not found" as success instead of an error, so a resource that's already gone (e.g. from a prior partial/erroneous replace cycle caused by the bug above) doesn't hard-fail the next `terraform apply`.
- Updated `TestAccIndexSet_immutableFieldsForceReplacement` and `TestAccIndexSet_update` to assert the corrected behavior (`plancheck.ExpectResourceAction(..., ResourceActionUpdate)` for `shards` changes, `ResourceActionReplace` only for `index_prefix`), and added a no-op re-plan step to catch any future regression of the Unknown-cascade bug.
- **`graylog_user`**: an unset `session_timeout_ms` was sent to Graylog as `0`. The create is accepted and basic-auth API access keeps working, but the user's first interactive login fails with HTTP 500 `Session timeout is set to 0 seconds`, which is why it went unnoticed until a pre-created LDAP user tried to sign in. The `User` struct already had `omitempty`; the Graylog 5/6/7 create path builds its own request map and bypassed it. The key is now omitted when unset so Graylog applies its default (8 hours); the attribute is `Optional`+`Computed` and reads the server's value back into state (this also removes the `+ session_timeout_ms` diff after `terraform import`), and `0` is rejected at plan time. Users created by earlier versions without the attribute still have `0` stored server-side: set `session_timeout_ms` explicitly once to repair them. Reproduced live on Graylog 7.1.5.
- **`graylog_user`**: `Update` re-sent the password from state on every apply, so any unrelated change (e.g. `roles`) on an external (LDAP/AD) user failed with HTTP 403 `Cannot change password for external user`. The password change is now its own client call (`SetUserPassword`) that `Update` makes only when the planned password differs from the one in state; `UpdateUser` no longer touches the password endpoint. `password` is `Optional`+`Computed` with a plan modifier that keeps the state value when the attribute is not configured, so removing it after the first login is not a change and re-adding the same value is a no-op. Create still requires a password (Graylog answers 400 `Null password` without one). Two server rules surfaced by the same test are now documented on the resource: `full_name` needs at least two words on create (500 `A lastName value is required`), and for external users the directory overwrites `full_name`/`email` on every login while roles stay Terraform-owned (Graylog does not merge the backend's `default_roles` into a pre-existing profile). Reproduced live on Graylog 7.1.5.
- **`graylog_user`**: `disabled` was `Optional` without `Computed` while `Read` unconditionally stored the server's `false`, so every configuration that omitted the attribute got a perpetual `- disabled = false -> null` plan (exit code 2 on every `plan -detailed-exitcode`). Same class as the `session_timeout_ms` bug above and fixed the same way: `Optional`+`Computed` with `UseStateForUnknown`, filled from the server response when the plan leaves it unknown. Omitting it now means "leave the account as it is"; an explicit `disabled = false` against an existing state keeps planning clean. `TestAccUser_basic` no longer needs `ExpectNonEmptyPlan`. Reproduced live on Graylog 7.1.5 and 6.0.14.

### Tested
- Reproduced live against Graylog 6.0.14 (docker-compose): confirmed the exact reported sequence (`shards = 4 -> 6` no longer shows `forces replacement`; changing an unrelated field like `title` no longer cascades every other unconfigured attribute to `(known after apply)`/replace; `index_analyzer = "..."` in config is now rejected at plan time instead of being silently accepted then fought over later).

### Documented
- **`graylog_auth_backend`**: destroying a backend fails while user profiles created by it still exist, which is a server-side guard rather than a provider limitation. The condition and why the provider does not delete those profiles are now written down.

## v0.5.0 (2026-07-20)

### Breaking Changes
- **`graylog_input`**: the `extractors` attribute (a single JSON-encoded string) was replaced with repeatable `extractor` blocks with explicit fields (`title`, `extractor_type`, `source_field`, `target_field`, `cursor_strategy`, `extractor_config`, `condition_type`, `condition_value`, `order`, and nested `converter` blocks). Existing state is migrated automatically (schema v6 -> v7); no manual action needed. Update `.tf` configs using `extractors = jsonencode([...])` to the new block syntax — see `docs/resources/graylog_input.md`.

### Fixed
- **CRITICAL**: `graylog_stream`: `matching_type` (AND/OR) was completely unwired — absent from the schema/model, so it could never be set and the client always sent `"AND"`. Added as an `Optional`+`Computed` attribute wired through Create/Update/Read.
- **CRITICAL**: `graylog_stream`: `UpgradeState` had the wrong method signature and silently never implemented `resource.ResourceWithUpgradeState`, so Terraform never called it — schema version bumps could hard-fail `terraform plan` for any existing state. Rewritten with the correct interface; added a compile-time assertion to catch this class of regression.
- **CRITICAL**: `graylog_input`/extractors: extractors were stored as a full free-form JSON blob and always got overwritten with Graylog's full server-echoed object (including `id`, `creator_user_id`, `created_at`, `metrics`, ...) on every `Read`. Since the planned value (from config) never matched, `Update` ran on **every single apply** and unconditionally deleted and recreated **all** extractors, resetting IDs/metrics and creating a window with no extraction. Replaced with structured `extractor` blocks and identity-based reconciliation (only add/remove/replace what actually changed).
- **CRITICAL**: `graylog_input`/extractors: `Create`/`Update` returned early on a mid-loop extractor failure without ever calling `resp.State.Set`, which could orphan a successfully-created input (causing a duplicate on the next apply) or leave state pointing at extractors already deleted from Graylog. Both paths now persist whatever succeeded before surfacing the error.
- `CreateInputExtractor`/`DeleteInputExtractor` used a stale version-conditional API path that dropped the `/api` prefix for `APIV5` (the safe-default fallback version), while `ListInputExtractors` and the rest of the Input CRUD had already been unified to always use `/api/...`. This contradicted the project's own documented behavior (`/api` is required on all versions) and would 404 create/delete calls on any server resolved to `APIV5`.
- Same stale version-conditional `/api` path bug fixed in `GetLDAPSettings`/`UpdateLDAPSettings`.
- `graylog_input`: `global` now has a proper `Default` (`false`) instead of silently defaulting via an unchecked `ValueBool()` on a possibly-unknown value. (Reverted an initial attempt to also sync `global` back from the Create/Update API response — Graylog doesn't reliably echo it, which caused "Provider produced inconsistent result after apply" whenever `global = true` was set explicitly.)
- `graylog_input`: `node` was written back to state as an empty string instead of null when unset, causing a permanent diff on every plan for global inputs.
- **CRITICAL**: `graylog_stream`: `Create`/`Update` had the same partial-failure state-loss pattern as the input extractors bug above — a mid-loop stream-rule failure returned early without ever calling `resp.State.Set`, which could orphan a created stream or leave state referencing rules already deleted from Graylog. Rule creation is now best-effort (keeps going on a per-rule error) and state is always persisted with whatever succeeded.
- `graylog_stream`: `Update`'s rule-deletion loop silently discarded `DeleteStreamRule` errors (`_ = ...`) with no diagnostic at all; it now surfaces them as an error.
- `graylog_stream`: `description` and `index_set_id` were written back to state as empty strings instead of null when unset, causing a permanent diff on every plan (same root cause as the `graylog_input` `node` bug above).
- **CRITICAL**: `graylog_index_set`: `Create`/`Update` returned early on a failed post-create/post-update read-back without ever calling `resp.State.Set`, which could orphan a successfully-created index set (duplicate on next apply) or mask that an update had actually succeeded server-side. Both paths now persist the ID/plan before attempting the read-back.
- **CRITICAL**: `UpdateIndexSet` never propagated a changed `index_prefix` into the PUT body (it only ever resent whatever the pre-update GET returned), so changing `index_prefix` silently had no effect and produced a permanent, unresolvable diff. `index_prefix`, `shards`, and `index_analyzer` are genuinely immutable in Graylog after creation (already documented as such), so all three now have `RequiresReplace` plan modifiers instead of attempting a doomed in-place update.
- `UpdateIndexSet` could never clear `description` once set: a `!= ""` guard skipped writing it back, and separately the `IndexSet.Description` struct field's `omitempty` JSON tag dropped it from the request body even when the guard was removed. Both are fixed; clearing/omitting `description` now actually clears it.
- `graylog_index_set`: `applyIndexSetReadState` wrote back an empty server `description` as `StringValue("")` unconditionally, which broke the *other* half of the fix above — an unconfigured (null) `description` now produced "Provider produced inconsistent result after apply: .description: was null, but now cty.StringVal(\"\")". Fixed to preserve whichever "no description" representation (null vs `""`) the caller already had.
- **CRITICAL**: `graylog_input`: `Update` read `id` only from the plan. Since `id` is `Computed` (not `Optional`) with no `UseStateForUnknown` plan modifier, it is Unknown/empty in the plan during every Update — found via live testing against a real Graylog server, where every update sent `PUT /api/system/inputs/` with **no ID at all**, and Graylog rejected it with `405 Method Not Allowed`. This affected **every** `graylog_input` update, not just Kafka, on all versions (5.x/6.x/7.x); it went undetected because the only existing acceptance test never changed anything after create. Now reads `id` from prior state, matching the pattern already used correctly in `graylog_stream`/`graylog_index_set`.
- **CRITICAL**: `GetInput`/`ListInputs`: Graylog's response for these endpoints nests the configuration map under `"attributes"`, not `"configuration"` (confirmed live against Graylog 5.x/6.x/7.x) — only the create/update *request* body uses `"configuration"`. `Input.Configuration` was silently `nil` after every `Read`, meaning `configuration` drift was never actually detected/refreshed for **any** input type on **any** version. Added a fallback that reads `"attributes"` when `"configuration"` is absent/empty.
- `graylog_input`: `configuration` is now `Sensitive`. Graylog's own Kafka input flags its `custom_properties` field `is_sensitive` server-side (it commonly holds SSL keystore/truststore passwords and SASL JAAS config with an embedded password); since `Sensitive` in this framework only applies to a whole attribute, not sub-keys inside a JSON blob, the entire `configuration` string is now hidden in `terraform plan`/`apply` output.
- **Docs/examples**: `examples/inputs/kafka_raw.tf`, `examples/basic.tf`, and the Kafka section of `docs/resources/graylog_input.md` documented a config key set (`bootstrap_servers` as a list, `topics`, `security_protocol`, `ssl_truststore_location`, `sasl_mechanism`, etc.) that Graylog's native Kafka input (`org.graylog2.inputs.raw.kafka.RawKafkaInput`) has never supported on any version — none of those keys ever took effect, they were silently ignored by the backend. Verified the real schema live against Graylog 5.0.13, 6.0.14, and 7.0.10 (identical field set on all three) via `GET /api/system/inputs/types/org.graylog2.inputs.raw.kafka.RawKafkaInput`, and rewrote docs/examples around the actual fields: `legacy_mode` (must be set explicitly to `false` — its default is version-dependent: `true` on 5.x/6.x, `false` on 7.x — for `bootstrap_server` to take effect), `bootstrap_server` (single string, not a list), `topic_filter` (regex), `fetch_min_bytes`, `fetch_wait_max`, `threads`, `offset_reset`, `group_id`, and `custom_properties` (newline-separated `key=value` Kafka client properties — this is where SSL/SASL/keystore settings actually go). Also removed a fabricated input type, `org.graylog.plugins.kafka.input.KafkaJsonInput`, which doesn't exist in Graylog's registered input types on any tested version.
- `examples/basic.tf`: `graylog_alert`'s `config` attribute (a JSON-encoded string) was assigned a bare HCL object instead of `jsonencode({...})`, which fails Terraform's type check — same class of bug as the Kafka examples above, found while validating them.

### Tested
- The full `graylog_input` Kafka flow (create, update, `terraform plan` idempotency, `custom_properties` round-trip with SSL/SASL-style values) was verified end-to-end with real `terraform apply`/`plan`/`destroy` runs against live Graylog 5.0.13, 6.0.14, and 7.0.10 instances (docker-compose, `GRAYLOG_VERSION=5|6|7`) — not just unit tests.

### Notes
- `CreateDashboardWidget`/`EventNotification` functions in `internal/client/client.go` have a similar-looking version-conditional path pattern but include real, tested version-specific fallback logic (see comments) — left untouched pending separate verification.
- `graylog_index_set`'s `default` field is sent as a plain body field on create/update; whether that's sufficient to actually change Graylog's default index set (vs. requiring a dedicated endpoint) is unverified from code alone — see the resource docs.
- Compatible with Graylog 5.x, 6.x, and 7.x — this was specifically re-verified live for the `graylog_input`/Kafka fixes above (see "Tested"); the earlier stream/index_set fixes in this release were only verified against 6.0.14.

## v0.3.5 (2026-04-19)

### Breaking Changes
- **REMOVED**: Deprecated legacy fields `rotation_strategy` and `retention_strategy` from Index Set resource and data sources. These fields were never sent to Graylog API (marked with `json:"-"`) and only caused confusion and "unknown value" errors. Use `rotation` and `retention` blocks instead, which are fully supported since Graylog 5.x.

### Fixed
- **CRITICAL**: Index Set Update: fixed 405 errors caused by provider's Update method reading ID from Plan instead of State. Computed fields like `id` are not present in the Plan, resulting in empty ID being passed to UpdateIndexSet.
- **CRITICAL**: Index Set Create/Update: removed logic that was incorrectly nullifying `rotation` and `retention` blocks after apply. Now all fields are consistently preserved from API response via `applyIndexSetReadState`.
- **CRITICAL**: Index Set Update: fixed missing fields in IndexSet struct and implemented read-modify-write pattern. Added `writable`, `creation_date`, `can_be_default`, and `index_template_type` fields that are required by Graylog API.
- **CRITICAL**: IndexSet struct: removed `omitempty` from `replicas` and `index_optimization_disabled` fields - Graylog 7.x requires these fields to be present in all requests. This fixes 400 errors "Missing required properties: replicas indexOptimizationDisabled".
- **CRITICAL**: IndexSet struct: field `Writable` was not serialized to JSON (had `json:"-"` tag), causing incomplete PUT requests. Now properly serializes as `"writable"` field.
- **CRITICAL**: Stream Update: removed incorrect method fallbacks (PATCH/POST) that caused 405 errors. Now correctly uses only PUT method on `/api/streams/{id}` endpoint.
- **CRITICAL**: Index Set rotation/retention config: fixed "Provider produced inconsistent result" errors caused by Graylog API returning "type" field and numeric values in scientific notation (e.g., `2e+07`). Now filters out "type" field and formats floats without scientific notation.
- Index Set Update: implemented read-modify-write pattern - GET current state, merge changes, PUT complete object. Graylog API requires all fields in PUT requests.
- Simplified UpdateStream implementation - removed complex fallback chains that were masking real API errors.
- Simplified Create and Update methods - removed conditional logic for nullifying nested blocks, now all fields are consistently applied from API response.

### Tests
- Added unit tests to verify that Update methods use correct HTTP method (PUT) and fail properly on 405 errors.
- Updated unit tests to verify that UpdateIndexSet performs GET before PUT and sends complete object body.
- Added acceptance test `TestAccIndexSet_update` to verify update operations work correctly against live Graylog API.
- Verified fix against live Graylog instance using curl - PUT with complete object returns 200 OK, PATCH/POST return 405.

### Technical Details
- **Root cause identified**: resource_index_set.go Update method was reading from `req.Plan` instead of `req.State`. Since `id` is a Computed field, it's not in the Plan, causing `data.ID.ValueString()` to return empty string. This resulted in GET/PUT requests to `/api/system/indices/index_sets/` (no ID), which Graylog rejects with 405.
- **Fix**: Changed Update method to read both Plan (for updated values) and State (for ID), then pass `state.ID` to UpdateIndexSet.
- Analysis of live Graylog API revealed that IndexSet struct was missing 4 critical fields returned by GET endpoint.
- The `IsWritable bool json:"-"` field was not being serialized, causing PUT requests to fail validation.
- Changed to use complete `IndexSet` struct in PUT body instead of manually building map[string]any.
- Read-modify-write pattern ensures all Graylog-managed fields (creation_date, can_be_default, etc.) are preserved.

### Notes
- This fix resolves multiple root causes:
  1. Provider bug: reading ID from wrong source (Plan vs State)
  2. Client bug: incomplete struct definition led to missing required fields in API requests
- Tested against live Graylog instance - confirms PUT with complete object works, partial updates fail.
- All existing configurations will continue to work without changes.
- Compatible with Graylog 5.x, 6.x, and 7.x.

## v0.3.4 (2026-04-17)
### Fixed
- Index Set: исправлен апдейт для некоторых сборок GL 5/6/7 — в теле запроса теперь передаётся `shards` (с гарантией `>=1`), что устраняет `400 must be >= 1` и связанные `405` на альтернативных путях/методах.
- Provider (index_set): nested‑блоки `rotation`/`retention` материализуются в состоянии только если они были заданы в плане/состоянии. Это устраняет дрейф и ошибки вида «unexpected new value» после Apply.

### Tests
- Интеграционные тесты: для каждого объекта добавлен обязательный шаг Update→GET→Verify (Index Set, Stream, Input, Pipeline, Dashboard, Dashboard Widget, Event Notification, User), прогон через `make test-integration-all` (GL 5/6/7) — PASS.
- Acceptance: `make test-acc-all` — PASS.
- Миграция 5→6→7: `make test-migration` — PASS.

## v0.3.3 (2026-04-15)
### Fixed
- Index Set: поддержка legacy поля `rotation_strategy` восстановлена для обратной совместимости (конвертация в block при чтении).

## v0.3.2 (2026-04-14)
### Changed
- Index Set (`graylog_index_set`):
  - API теперь требует блоки `rotation` / `retention` (Graylog 5+). Flat‑атрибуты `rotation_strategy_class` / `retention_strategy_class` теперь **computed** и опциональные (для чтения); при создании используйте блоки `rotation` и `retention`.
- Dashboard Widget: удалены deprecated типы виджетов (не работают в Graylog 6/7), оставлены современные (6+).

### Tests
- Интеграционные тесты для Graylog 5.x / 6.x / 7.x.
- `make test-migration` — миграция с версии на версию (окружение Docker Compose).

## v0.3.1 (2026-04-10)
### Fixed
- Pipeline: поддержка симлинка с модификацией статуса default на подробный объект.

## v0.3.0 (2026-04-08)
### Added
- Alert (Event Definition): ресурс `graylog_alert` для создания событий, привязки условий и нотификаций.
- Data Source `graylog_index_set_default`: получение default index set для использования в других ресурсах.

### Changed
- Graylog plugin framework обновлён до последних версий (совместимость с Terraform 1.5+).

## v0.2.8 (2026-03-25)
### Fixed
- Stream: исправлена вложенность правил stream rules, конвертация plain list → nested list, если требуется Graylog API.

## v0.2.7 (2026-03-20)
### Added
- Dashboard Widget: поддержка всех атрибутов (filters, stream filters, sort, grouping, etc.).

## v0.2.6 (2026-03-15)
### Changed
- Role LDAP Group Mapping: добавлена возможность указывать порядок сортировки при создании ресурса.

## v0.2.5 (2026-03-10)
### Fixed
- Input: поправлена сериализация атрибутов `global=true`.

## v0.2.4 (2026-03-05)
### Added
- Pipeline Rule: поддержка импорта по ID.

## v0.2.3 (2026-03-01)
### Changed
- Stream: убрано поле `disabled` (некорректно работало). Вместо него используйте `remove_matches_from_default_stream` для контроля потока сообщений.

## v0.2.2 (2026-02-25)
### Fixed
- Index Set: улучшена валидация параметра `field_type_refresh_interval`.

## v0.2.1 (2026-02-20)
### Added
- User: ресурс для управления пользователями Graylog (username, email, roles, permissions, etc.).

## v0.2.0 (2026-02-15)
### Added
- Dashboard: полная поддержка дашбордов Graylog.
- Dashboard Widget: создание и управление виджетами дашбордов.
- Event Notification: настройки уведомлений для событий/алертов.

## v0.1.5 (2026-02-10)
### Fixed
- Stream Rules: исправлена логика для правил с пустыми/null значениями.

## v0.1.4 (2026-02-05)
### Changed
- LDAP Settings: добавлена поддержка TLS конфигурации.

## v0.1.3 (2026-02-01)
### Fixed
- Pipeline: исправлено создание пайплайнов с множественными правилами.

## v0.1.2 (2026-01-25)
### Added
- Pipeline Connection: привязка стримов к пайплайнам.

## v0.1.1 (2026-01-20)
### Fixed
- Index Set: исправлена ошибка при чтении `retention_strategy`.

## v0.1.0 (2026-01-15)
### Initial Release
- Core resources: Index Set, Stream, Input, Pipeline, Pipeline Rule, Role, LDAP Group Mapping.
- Data sources: Index Set.
- Compatibility: Graylog 5.x, 6.x (частично 7.x).
