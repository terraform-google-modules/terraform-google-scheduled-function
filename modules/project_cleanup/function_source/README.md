# Project Cleanup Utility

This is a simple utility that scans a GCP organization for projects matching certain criteria, and enqueues such projects for deletion. Currently supported criteria are the combination of:

- **Age:** Only projects older than the configured age, in hours, will be marked for deletion.
- **Key-Value Pair Include:** Only projects whose labels contain the provided key-value pair will be marked for deletion.
- **Key-Value Pair Exclude:** Projects whose labels contain the provided key-value pair won't be marked for deletion.
- **Folder ID:** Only projects under this Folder ID will be recursively marked for deletion.
- **Folder ID Exclude:** Folders in this list (and their sub-folders/projects) won't be traversed or marked for deletion.
- **Service Perimeters:** Empty or obsolete VPC-SC Service Perimeters whose member projects no longer exist will be marked for deletion if their description is exactly `<flag>_<RFC3339_timestamp>` (where `<flag>` is in `PERIMETER_CLEANUP_FLAGS`) with a timestamp older than `MAX_PROJECT_AGE_HOURS`. Perimeters with non-project resources are preserved.
- **Access Levels:** Stale VPC-SC Access Levels unused by any Service Perimeter or other Access Level will be marked for deletion if their description is exactly `<flag>_<RFC3339_timestamp>` (where `<flag>` is in `PERIMETER_CLEANUP_FLAGS`) with a timestamp older than `MAX_PROJECT_AGE_HOURS`.
- **Scoped Access Policies:** When enabled, Scoped Access Policies whose title matches `TARGET_INCLUDED_SCOPED_POLICIES` and whose scopes are in `DELETE_REQUESTED` state will be cleaned up. Note that this evaluation is organization-wide (ignoring `TARGET_FOLDER_ID`, `TARGET_EXCLUDED_FOLDERS`, and `MAX_PROJECT_AGE_HOURS`), and permanently deletes matching policies even if their scoped projects or folders could still be restored during the 30-day `DELETE_REQUESTED` window.
- **Shared VPC (XPN):** If enabled, Shared VPC host and service project associations will be disabled before host project deletion once all associated service projects are deleted. Host deletion is deferred as long as any associated service project remains active.

All applicable criteria must be met for a project to be deleted.

## Environment Configuration

The following environment variables may be specified to configure the cleanup utility:

| Name | Description | Type | Default | Required |
|------|-------------|:----:|:-----:|:-----:|
| `ACCESS_POLICY_NAME` | The name or numeric ID of the Access Policy to clean resources from (e.g., `accessPolicies/123456789` or `123456789`). Required if perimeter or access level cleanup is enabled. | `string` | n/a | no |
| `BILLING_ACCOUNT` | Billing Account used to provision resources. | `string` | n/a | no |
| `BILLING_SINKS_PAGE_SIZE ` | The maximum number of Billing Account Log Sinks to return in the call to `BillingAccountsSinksService.List` service. | `number` | n/a | yes |
| `CLEAN_UP_BILLING_SINKS` | Clean up Billing Account Sinks. | `bool` | n/a | yes |
| `CLEAN_UP_CAI_FEEDS`| Clean up organization level Cloud Asset Inventory Feeds. | `bool` | n/a | yes |
| `CLEAN_UP_EMPTY_PERIMETERS` | Clean up empty or obsolete VPC-SC Service Perimeters. | `bool` | n/a | yes |
| `CLEAN_UP_SCC_NOTIFICATIONS` | Clean up organization level Security Command Center notifications. | `bool` | n/a | yes |
| `CLEAN_UP_SCOPED_ACCESS_POLICIES` | Clean up Scoped Access Policies whose scopes are in DELETE_REQUESTED state. Required; exits fatally if unset. | `bool` | n/a | yes |
| `CLEAN_UP_SHARED_VPC` | Disable Shared VPC host and resource associations for projects before deletion once all associated service projects are deleted. Host deletion is deferred as long as any associated service project remains active. | `bool` | n/a | yes |
| `CLEAN_UP_STALE_ACCESS_LEVELS` | Clean up stale Access Levels unused by any Service Perimeter or other Access Level. | `bool` | n/a | yes |
| `CLEAN_UP_TAG_KEYS` | Clean up organization level Tag Keys. | `bool` | n/a | yes |
| `DRY_RUN` | If `true`, the function will only log what it would delete without performing deletions. Required; exits fatally if unset. | `bool` | n/a | yes |
| `MAX_PROJECT_AGE_HOURS` | The resource age, in hours, at which point deletion should be considered | integer | n/a | yes |
| `PERIMETER_CLEANUP_FLAGS` | JSON array string of flags used to identify test perimeters and access levels for cleanup (e.g., `["tftest", "ci"]`). | `list(string)` | n/a | no |
| `SCC_NOTIFICATIONS_PAGE_SIZE` | The maximum number of notification configs to return in the call to `ListNotificationConfigs` service. The minimun value is 1 and the maximum value is 1000. | `number` | n/a | yes |
| `TARGET_BILLING_SINKS` | List of Billing Account Log Sinks names regex that will be deleted. Regex example: `.*/sinks/sk-c-logging-.*-billing-.*` | `list(string)` | n/a | no |
| `TARGET_EXCLUDED_FOLDERS` | JSON array string of Folder IDs to exclude from recursion and project cleanup (e.g., `["1234567890"]`). Invalid IDs exit fatally. | `list(string)` | n/a | no |
| `TARGET_EXCLUDED_LABELS` | Labels to match on for identifying projects to avoid deletion | string | n/a | no |
| `TARGET_EXCLUDED_TAGKEYS` | List of organization Tag Key short names that won't be deleted. | `list(string)` | n/a | no |
| `TARGET_FOLDER_ID` | Folder ID to delete projects under | string | n/a | yes |
| `TARGET_INCLUDED_FEEDS` | List of organization level Cloud Asset Inventory feeds that should be deleted. Regex example: `.*/feeds/fd-cai-monitoring-.*` | `list(string)` | n/a | no |
| `TARGET_INCLUDED_LABELS` | Labels to match on for identifying projects to delete | string | n/a | no |
| `TARGET_INCLUDED_SCC_NOTIFICATIONS` | List of organization Security Command Center notifications names regex that will be deleted. Regex example: `.*/notificationConfigs/scc-notify-.*` | `list(string)` | n/a | no |
| `TARGET_INCLUDED_SCOPED_POLICIES` | List of Scoped Access Policy titles regex that will be deleted. Regex example: `^ci-.*` | `list(string)` | n/a | no |
| `TARGET_ORGANIZATION_ID` | The organization ID whose projects to clean up | `string` | n/a | yes |

## Required Permissions

This Cloud Function must be run as a Service Account with the `Organization Administrator` (`roles/resourcemanager.organizationAdmin`) role.
If `CLEAN_UP_BILLING_SINKS` is enabled the Service Account running the Cloud Function needs role Logs Configuration Writer(`roles/logging.configWriter`) in the billing account `BILLING_ACCOUNT`.
If `CLEAN_UP_EMPTY_PERIMETERS`, `CLEAN_UP_STALE_ACCESS_LEVELS`, or `CLEAN_UP_SCOPED_ACCESS_POLICIES` is enabled, the Service Account running the Cloud Function needs role Access Context Manager Policy Editor (`roles/accesscontextmanager.policyEditor`) in the organization.
If `CLEAN_UP_SHARED_VPC` is enabled, the Service Account running the Cloud Function needs role Compute Shared VPC Admin (`roles/compute.xpnAdmin`) in the organization.
