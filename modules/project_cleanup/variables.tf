/**
 * Copyright 2019 Google LLC
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *      http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

variable "function_timeout_s" {
  type        = number
  default     = 500
  description = "The amount of time in seconds allotted for the execution of the function."
}

variable "organization_id" {
  type        = string
  description = "The organization ID whose projects to clean up"
}

variable "clean_up_org_level_cai_feeds" {
  type        = bool
  description = "Clean up organization level Cloud Asset Inventory Feeds."
  default     = false
}

variable "target_included_feeds" {
  type        = list(string)
  description = "List of organization level Cloud Asset Inventory feeds that should be deleted. Regex example: `.*/feeds/fd-cai-monitoring-.*` "
  default     = []
}

variable "project_id" {
  type        = string
  description = "The project ID to host the scheduled function in"
}

variable "region" {
  type        = string
  description = "The region the project is in"
}

variable "job_schedule" {
  type        = string
  description = "Cleaner function run frequency, in cron syntax"
  default     = "*/5 * * * *"
}

variable "topic_name" {
  type        = string
  description = "Name of pubsub topic connecting the scheduled projects cleanup function"
  default     = "pubsub_scheduled_project_cleaner"
}

variable "target_tag_name" {
  type        = string
  description = "The name of a tag to filter GCP projects on for consideration by the cleanup utility (legacy, use `target_included_labels` map instead)."
  default     = ""
}

variable "target_tag_value" {
  type        = string
  description = "The value of a tag to filter GCP projects on for consideration by the cleanup utility (legacy, use `target_included_labels` map instead)."
  default     = ""
}

variable "max_project_age_in_hours" {
  type        = number
  description = "The maximum number of hours that a GCP project, perimeter, or access level can exist before being considered for cleanup."
  default     = 6
}

variable "target_excluded_labels" {
  type        = map(string)
  description = "Map of project lablels that won't be deleted."
  default     = {}
}

variable "target_included_labels" {
  type        = map(string)
  description = "Map of project lablels that will be deleted."
  default     = {}
}

variable "clean_up_org_level_scc_notifications" {
  type        = bool
  description = "Clean up organization level Security Command Center notifications."
  default     = false
}

variable "target_included_scc_notifications" {
  type        = list(string)
  description = "List of organization Security Command Center notifications names regex that will be deleted. Regex example: `.*/notificationConfigs/scc-notify-.*` "
  default     = []
}

variable "list_scc_notifications_page_size" {
  type        = number
  description = "The maximum number of notification configs to return in the call to `ListNotificationConfigs` service. The minimun value is 1 and the maximum value is 1000."
  default     = 500
}

variable "clean_up_org_level_tag_keys" {
  type        = bool
  description = "Clean up organization level Tag Keys."
  default     = false
}

variable "target_excluded_tagkeys" {
  type        = list(string)
  description = "List of organization Tag Key short names that won't be deleted."
  default     = []
}

variable "clean_up_billing_sinks" {
  type        = bool
  description = "Clean up Billing Account Sinks."
  default     = false
}

variable "billing_account" {
  type        = string
  description = "Billing Account used to provision resources."
  default     = ""
}

variable "target_billing_sinks" {
  type        = list(string)
  description = "List of Billing Account Log Sinks names regex that will be deleted. Regex example: `.*/sinks/sk-c-logging-.*-billing-.*` "
  default     = []
}

variable "list_billing_sinks_page_size" {
  type        = number
  description = "The maximum number of Billing Account Log Sinks to return in the call to `BillingAccountsSinksService.List` service."
  default     = 200
}

variable "target_folder_id" {
  type        = string
  description = "Folder ID to delete all projects under."
  default     = ""
}

variable "dry_run" {
  type        = bool
  default     = false
  description = "If true, the cleanup function will only log what it would delete without performing deletions."
}

variable "target_excluded_folders" {
  type        = list(string)
  default     = []
  description = "List of folder IDs (e.g. [\"1234567890\"]) to exclude from project and folder deletion. Projects and subfolders within these folders will be ignored."

  validation {
    condition = alltrue([
      for f in var.target_excluded_folders : can(regex("^(folders/)?[0-9]+$", trimspace(f)))
    ])
    error_message = "All target_excluded_folders entries must be numeric folder IDs, optionally prefixed with 'folders/'."
  }
}

variable "clean_up_empty_perimeters" {
  type        = bool
  default     = false
  description = "If true, the function will clean up empty or obsolete VPC-SC Service Perimeters."
}

variable "clean_up_stale_access_levels" {
  type        = bool
  default     = false
  description = "If true, the function will clean up stale Access Levels that are unused by any Service Perimeter or other Access Level."
}

variable "access_policy_name" {
  type        = string
  default     = ""
  description = "The name or numeric ID of the Access Policy to clean resources from (e.g. 'accessPolicies/123456789' or '123456789'). Required if clean_up_empty_perimeters or clean_up_stale_access_levels is true."

  validation {
    condition     = var.access_policy_name == "" || can(regex("^(accessPolicies/)?[0-9]+$", trimspace(var.access_policy_name)))
    error_message = "access_policy_name must be empty or a numeric ID, optionally prefixed with 'accessPolicies/'."
  }
}

variable "perimeter_cleanup_flags" {
  type        = list(string)
  default     = []
  description = "A list of string flags used to identify test perimeters and access levels for cleanup. The function requires the description field to exactly match the format '<flag>_<RFC3339_timestamp>'."

  validation {
    condition = alltrue([
      for flag in var.perimeter_cleanup_flags : length(regexall("_", flag)) == 0 && trimspace(flag) != ""
    ])
    error_message = "Flags in perimeter_cleanup_flags must not be empty and must not contain the '_' (underscore) character."
  }
}

variable "clean_up_shared_vpc" {
  type        = bool
  default     = false
  description = "If true, the function will disable Shared VPC host and resource associations for projects before deletion once all associated service projects are deleted. Host deletion is deferred as long as any associated service project remains active."
}

variable "clean_up_scoped_access_policies" {
  type        = bool
  default     = false
  description = "If true, the function will clean up Scoped Access Policies matching target_included_scoped_policies whose scopes (folders or projects) are in DELETE_REQUESTED state."
}

variable "target_included_scoped_policies" {
  type        = list(string)
  description = "List of Scoped Access Policy titles regex that will be deleted. Regex example: `^ci-.*`"
  default     = []

  validation {
    condition = alltrue([
      for r in var.target_included_scoped_policies : trimspace(r) != "" && can(regexall(r, ""))
    ])
    error_message = "All entries in target_included_scoped_policies must be valid, non-empty regular expressions."
  }
}
