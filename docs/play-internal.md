# Google Play Internal testing

When enabled, the [Android signing workflow](android-release.md) rolls out the
signed AAB to all opted-in internal testers of `dev.coddy.mobile`. It does not
require approval for each release. Closed testing and production stay manual.
The signed AAB and checksum remain on GitHub if Play rejects a release.

## Configure Google Cloud

Use an administered Google Cloud project, preferably dedicated to this workflow.
A Play administrator must already have created `dev.coddy.mobile`, configured
Play App Signing and its upload certificate, and uploaded the first build through
the Console if the Publishing API cannot yet open an edit. Do not create a
service account key or add a JSON credential to GitHub.

Run the following as a Google Cloud administrator, substituting the actual
project ID. Use a dedicated pool and do not add less-restricted providers to it.

```bash
PROJECT_ID=replace-with-your-google-cloud-project-id
POOL=coddy-play-internal
PROVIDER=github
SERVICE_ACCOUNT="coddy-play-internal@${PROJECT_ID}.iam.gserviceaccount.com"

gcloud services enable --project="$PROJECT_ID" \
  androidpublisher.googleapis.com iam.googleapis.com \
  iamcredentials.googleapis.com sts.googleapis.com cloudresourcemanager.googleapis.com

gcloud iam service-accounts create coddy-play-internal --project="$PROJECT_ID"
gcloud iam workload-identity-pools create "$POOL" --project="$PROJECT_ID" \
  --location=global --display-name='Coddy GitHub Play Internal'

MAPPING='google.subject=assertion.sub,attribute.repository_id=assertion.repository_id,attribute.repository_owner_id=assertion.repository_owner_id,attribute.ref=assertion.ref,attribute.environment=assertion.environment,attribute.event_name=assertion.event_name,attribute.workflow_ref=assertion.workflow_ref'
CONDITION="attribute.repository_id == '1503157354' && attribute.repository_owner_id == '270343782' && attribute.ref == 'refs/heads/main' && attribute.environment == 'play-internal' && attribute.event_name == 'workflow_dispatch' && attribute.workflow_ref == 'coddy-project/coddy-mobile/.github/workflows/play-upload.yaml@refs/heads/main'"

gcloud iam workload-identity-pools providers create-oidc "$PROVIDER" \
  --project="$PROJECT_ID" --location=global --workload-identity-pool="$POOL" \
  --issuer-uri=https://token.actions.githubusercontent.com \
  --attribute-mapping="$MAPPING" --attribute-condition="$CONDITION"

POOL_NAME=$(gcloud iam workload-identity-pools describe "$POOL" --project="$PROJECT_ID" \
  --location=global --format='value(name)')
gcloud iam service-accounts add-iam-policy-binding "$SERVICE_ACCOUNT" \
  --project="$PROJECT_ID" --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/${POOL_NAME}/attribute.repository_id/1503157354"

printf 'PLAY_INTERNAL_WIF_PROVIDER=%s/providers/%s\n' "$POOL_NAME" "$PROVIDER"
printf 'PLAY_INTERNAL_SERVICE_ACCOUNT=%s\n' "$SERVICE_ACCOUNT"
```

Leave the provider's allowed audiences at the Google default. The pinned auth
step requests the provider-specific audience and a short-lived access token with
only the Android Publisher OAuth scope. No credential file is created.

In Play Console, open **Users and permissions**, invite the service account,
and grant **View app information (read-only)** and **Release apps to testing
tracks** for `dev.coddy.mobile` only. Do not grant production permissions,
account-wide access, or tester management. Google grants testing permissions
across test tracks for the app, not for individual tracks or only for drafts;
the workflow writes only to the `internal` track.

## Configure GitHub and run

1. In `coddy-project/coddy-mobile`, create the environment `play-internal` under
   **Settings > Environments**. Restrict its deployment branches to `main` and
   leave required reviewers off. Protect changes to the workflow on `main`.
   Keep signing keys in the separate `play-upload` environment.
2. In `play-internal`, add `PLAY_INTERNAL_WIF_PROVIDER` and
   `PLAY_INTERNAL_SERVICE_ACCOUNT` as environment variables using the values
   printed above. The provider path uses the numeric **Cloud project number**.
3. Set the **repository** Actions variable `PLAY_INTERNAL_ENABLED` to `true`
   only after the environment protection and Google grants are configured.
   Removing it or setting it to `false` disables the Play job without disabling
   signing. Revoke the WIF binding or disable the provider for emergency access
   revocation; also cancel any running or waiting deployments.
4. Each Android release dispatches **Sign Android upload bundle** on `main`.
   For a manual run, supply the published `X.Y.Z` tag. Clear **Roll out to
   Google Play Internal testing after signing** to sign only. From the CLI,
   use `-f rollout_internal=false` for the same effect.

## Safety and retries

The job checks the exact release asset against the signing job's SHA-256.
Signing checks the original build, package, tag, version code, payload and
upload certificate. Play must report the same version code and SHA-256.

Before uploading, the job compares the active releases in the edit with the
live release summaries. It stops on an ambiguous track (`internal` vs `qa`),
a draft, a pending, halted or staged release, a downgrade or a digest conflict.
A matching published version is a no-op. A newer bundle replaces the previous
internal release with a single `completed` release. The job checks the track
update and commits with `changesInReviewBehavior=ERROR_IF_IN_REVIEW` so it
cannot cancel an ongoing review. Avoid concurrent edits in Play Console.

GitHub runs one Play job at a time for this package and may replace an older
pending job. The script never retries a write. After commit it checks the live
release summaries for `PUBLISHED` and the requested version code. This does
not mean that a particular device has downloaded the update. If the commit or
publication is unconfirmed, check **Testing > Internal testing > Releases** and
**Publishing overview** before dispatching again. Resolve any pending changes
in Play Console rather than weakening the commit guard. The original build
artifact must still be available for signing verification (14 days).

References: [Google WIF setup](https://cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines),
[GitHub OIDC claims](https://docs.github.com/en/actions/reference/security/oidc),
[Play API setup](https://developers.google.com/android-publisher/getting_started),
[Play track edits](https://developers.google.com/android-publisher/tracks),
[release summaries](https://developers.google.com/android-publisher/api-ref/rest/v3/applications.tracks.releases/list),
[commit flags](https://developers.google.com/android-publisher/api-ref/rest/v3/edits/commit)
and [Play edit concurrency](https://developers.google.com/android-publisher/concurrency-considerations).
