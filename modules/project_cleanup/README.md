# Old Project Cleanup Utility Module

This module schedules a job to clean up GCP projects older than a specified length of time, that match a particular labels. This job runs every 5 minutes via Google Cloud Scheduled Functions. Please see the [utility's readme](./function_source/README.md) for more information as to its operation and configuration.

## Requirements

### Enabled Services

The following services must be enabled on the project housing the cleanup function prior to invoking this module:

- Artifact Registry API (`artifactregistry.googleapis.com`)
- Cloud Functions (`cloudfunctions.googleapis.com`)
- Cloud Scheduler (`cloudscheduler.googleapis.com`)
- Cloud Resource Manager (`cloudresourcemanager.googleapis.com`)
- Compute Engine API (`compute.googleapis.com`)
- Cloud Asset API (`cloudasset.googleapis.com`)
- Security Command Center API (`securitycenter.googleapis.com`)
- Cloud Logging API (`logging.googleapis.com`)
- Access Context Manager API (`accesscontextmanager.googleapis.com`)
- Eventarc API (`eventarc.googleapis.com`)
- Cloud Run Admin API (`run.googleapis.com`)

For Eventarc service agent requirements, refer to the [root module README](../../README.md#eventarc-service-agent).

### Service Account

A service account with the necessary permissions listed in the [root module README](../../README.md#service-account) must be used. The module grants `roles/run.invoker` to the cleaner service account on the function's Cloud Run service, so the identity running Terraform also needs `run.services.setIamPolicy`, for example Cloud Run Admin (`roles/run.admin`).

<!-- BEGINNING OF PRE-COMMIT-TERRAFORM DOCS HOOK -->
## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|:--------:|
| access\_policy\_name | The name or numeric ID of the Access Policy to clean resources from (e.g. 'accessPolicies/123456789' or '123456789'). Required if clean\_up\_empty\_perimeters or clean\_up\_stale\_access\_levels is true. | `string` | `""` | no |
| billing\_account | Billing Account used to provision resources. | `string` | `""` | no |
| clean\_up\_billing\_sinks | Clean up Billing Account Sinks. | `bool` | `false` | no |
| clean\_up\_empty\_perimeters | If true, the function will clean up empty or obsolete VPC-SC Service Perimeters. | `bool` | `false` | no |
| clean\_up\_org\_level\_cai\_feeds | Clean up organization level Cloud Asset Inventory Feeds. | `bool` | `false` | no |
| clean\_up\_org\_level\_scc\_notifications | Clean up organization level Security Command Center notifications. | `bool` | `false` | no |
| clean\_up\_org\_level\_tag\_keys | Clean up organization level Tag Keys. | `bool` | `false` | no |
| clean\_up\_scoped\_access\_policies | If true, the function will clean up Scoped Access Policies matching target\_included\_scoped\_policies whose scopes (folders or projects) are in DELETE\_REQUESTED state. | `bool` | `false` | no |
| clean\_up\_shared\_vpc | If true, the function will disable Shared VPC host and resource associations for projects before deletion once all associated service projects are deleted. Host deletion is deferred as long as any associated service project remains active. | `bool` | `false` | no |
| clean\_up\_stale\_access\_levels | If true, the function will clean up stale Access Levels that are unused by any Service Perimeter or other Access Level. | `bool` | `false` | no |
| dry\_run | If true, the cleanup function will only log what it would delete without performing deletions. | `bool` | `false` | no |
| function\_timeout\_s | The amount of time in seconds allotted for the execution of the function. | `number` | `500` | no |
| job\_schedule | Cleaner function run frequency, in cron syntax | `string` | `"*/5 * * * *"` | no |
| list\_billing\_sinks\_page\_size | The maximum number of Billing Account Log Sinks to return in the call to `BillingAccountsSinksService.List` service. | `number` | `200` | no |
| list\_scc\_notifications\_page\_size | The maximum number of notification configs to return in the call to `ListNotificationConfigs` service. The minimun value is 1 and the maximum value is 1000. | `number` | `500` | no |
| max\_project\_age\_in\_hours | The maximum number of hours that a GCP project, perimeter, or access level can exist before being considered for cleanup. | `number` | `6` | no |
| organization\_id | The organization ID whose projects to clean up | `string` | n/a | yes |
| perimeter\_cleanup\_flags | A list of string flags used to identify test perimeters and access levels for cleanup. The function requires the description field to exactly match the format '<flag>\_<RFC3339\_timestamp>'. | `list(string)` | `[]` | no |
| project\_id | The project ID to host the scheduled function in | `string` | n/a | yes |
| region | The region the project is in | `string` | n/a | yes |
| target\_billing\_sinks | List of Billing Account Log Sinks names regex that will be deleted. Regex example: `.*/sinks/sk-c-logging-.*-billing-.*` | `list(string)` | `[]` | no |
| target\_excluded\_folders | List of folder IDs (e.g. ["1234567890"]) to exclude from project and folder deletion. Projects and subfolders within these folders will be ignored. | `list(string)` | `[]` | no |
| target\_excluded\_labels | Map of project lablels that won't be deleted. | `map(string)` | `{}` | no |
| target\_excluded\_tagkeys | List of organization Tag Key short names that won't be deleted. | `list(string)` | `[]` | no |
| target\_folder\_id | Folder ID to delete all projects under. | `string` | `""` | no |
| target\_included\_feeds | List of organization level Cloud Asset Inventory feeds that should be deleted. Regex example: `.*/feeds/fd-cai-monitoring-.*` | `list(string)` | `[]` | no |
| target\_included\_labels | Map of project lablels that will be deleted. | `map(string)` | `{}` | no |
| target\_included\_scc\_notifications | List of organization Security Command Center notifications names regex that will be deleted. Regex example: `.*/notificationConfigs/scc-notify-.*` | `list(string)` | `[]` | no |
| target\_included\_scoped\_policies | List of Scoped Access Policy titles regex that will be deleted. Regex example: `^ci-.*` | `list(string)` | `[]` | no |
| target\_tag\_name | The name of a tag to filter GCP projects on for consideration by the cleanup utility (legacy, use `target_included_labels` map instead). | `string` | `""` | no |
| target\_tag\_value | The value of a tag to filter GCP projects on for consideration by the cleanup utility (legacy, use `target_included_labels` map instead). | `string` | `""` | no |
| topic\_name | Name of pubsub topic connecting the scheduled projects cleanup function | `string` | `"pubsub_scheduled_project_cleaner"` | no |

## Outputs

| Name | Description |
|------|-------------|
| name | The name of the job created |
| project\_id | The project ID |

<!-- END OF PRE-COMMIT-TERRAFORM DOCS HOOK -->
