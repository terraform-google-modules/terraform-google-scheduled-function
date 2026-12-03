# Upgrading to v9.0

The `v9.0` release of `scheduled-function` is a major release that migrates from Cloud Functions (1st Gen) to Cloud Functions (2nd Gen).

## Breaking Changes

### Cloud Functions (2nd Gen) Migration
The module now uses `google_cloudfunctions2_function` backed by Cloud Run and Eventarc instead of `google_cloudfunctions_function`.

- **Removed Inputs:** `function_docker_registry`
- **Added Inputs:** `function_trigger_service_account_email`, `grant_trigger_run_invoker`

### CloudEvents Payload
Function source handlers triggered by Pub/Sub must support CloudEvents (e.g. `(ctx context.Context, e event.Event) error` in Go).

## Migration Notes

### Gen 1 to Gen 2 Name Conflict (409 Error)
Google Cloud does not allow creating a 2nd Gen function with the same name as an existing 1st Gen function in the same region.

During an in-place upgrade, Terraform may attempt to create the 2nd Gen function before destroying the 1st Gen function, resulting in a `409 Already Exists` error.

**Recommended Solution:**
1. While still on `v8.x` configuration, destroy the legacy 1st Gen function:
   ```bash
   terraform destroy -target=module.<MODULE_NAME>.module.main.google_cloudfunctions_function.main
   ```
2. Upgrade the module source to `v9.0.0` and run:
   ```bash
   terraform apply
   ```

**Alternative:** set a new `function_name`. The 1st Gen function is then destroyed and the 2nd Gen function is created under a different name, so there is no conflict. Both functions can exist for a short time and receive the same Pub/Sub messages, so make sure your function tolerates a duplicate run.

For `project_cleanup`, the 1st Gen function address is `module.<MODULE_NAME>.module.scheduled_project_cleaner.module.main.google_cloudfunctions_function.main`.

### Function Naming Rules
A 2nd Gen function is backed by a Cloud Run service with the same name. Cloud Run service IDs must begin with a letter, must not end with a hyphen and must have fewer than 50 characters. 1st Gen allowed up to 63 characters, so shorten longer names before upgrading.

### Storage Class Drift (`REGIONAL` -> `STANDARD`)
The v8 module (`event-function`) set `storage_class = "REGIONAL"` on the source bucket. v9 does not set it, so the provider default `STANDARD` applies and the plan shows an in-place update (`~ storage_class = "REGIONAL" -> "STANDARD"`). The bucket is not recreated; only the default storage class for new objects changes.

### Service Account and API Changes
- **APIs:** enable `eventarc.googleapis.com`, `run.googleapis.com`, `artifactregistry.googleapis.com` and `compute.googleapis.com`.
- **Eventarc service agent:** create it before the first deployment. See [Eventarc Service Agent](../README.md#eventarc-service-agent).
- **Deployer roles:** the identity running Terraform needs `roles/serviceusage.serviceUsageConsumer`. When a trigger service account is used and `grant_trigger_run_invoker = true`, it also needs `run.services.setIamPolicy`, for example `roles/run.admin`.
- **Default runtime service account:** 2nd Gen uses the Compute Engine default service account (`PROJECT_NUMBER-compute@developer.gserviceaccount.com`) instead of the App Engine default service account (`PROJECT_ID@appspot.gserviceaccount.com`).
- **Trigger identity:** if you set `function_service_account_email`, the Pub/Sub trigger now also uses that account, which needs `roles/run.invoker`. The module grants it on the function's Cloud Run service by default.
- **Build identity:** the build always uses the Compute Engine default service account. See [Function Identity](../README.md#function-identity) for its roles.
