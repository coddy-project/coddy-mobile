# Google Play Internal testing drafts

The existing [Android signing workflow](android-release.md) can also save a
**draft** for `dev.coddy.mobile` in Play Console under **Testing > Internal
testing**. It does not roll out to testers or modify any other track. The
GitHub Release still receives the signed AAB and checksum regardless of whether
Play deployment is enabled.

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
the protected workflow limits its own actions to Internal testing drafts.

## Configure GitHub and run

1. In `coddy-project/coddy-mobile`, create the environment `play-internal` under
   **Settings > Environments**. Restrict its deployment branches to `main` and
   configure required reviewers with self-review and administrator bypass
   disabled. Keep signing keys in the existing `play-upload` environment.
2. In `play-internal`, add `PLAY_INTERNAL_WIF_PROVIDER` and
   `PLAY_INTERNAL_SERVICE_ACCOUNT` as environment variables using the values
   printed above. The provider path uses the numeric **Cloud project number**.
3. Set the **repository** Actions variable `PLAY_INTERNAL_ENABLED` to `true`
   only after the environment protection and Google grants are configured.
   Removing it or setting it to `false` disables the Play job without disabling
   signing. Revoke the WIF binding or disable the provider for emergency access
   revocation; also cancel any running or waiting deployments.
4. Run **Sign Android upload bundle** from `main` with the published `X.Y.Z`
   release tag. The checkbox defaults to on so the job is queued automatically
   after successful signing once enabled. Clear it for a signing-only run. The
   Play job waits for environment approval before authenticating.
5. Before approving, verify in Play Console that there are no unpublished or
   in-review changes or existing drafts that could conflict with the edit.
   Avoid concurrent Console/API edits for any track of this app. After the run,
   check that the new release is **Draft** and any completed Internal release is
   still active. Any rollout or promotion is a separate manual decision.

## Safety and retries

The job downloads only the named signed release asset and verifies its SHA-256
against the successful signing job's output, not against mutable release text.
Signing already checks the original build provenance, package, tag, Android
version code, payload and upload certificate. Play must report the same version
code and SHA-256 before the uploaded bundle can be assigned to a draft.

The script requires a unique `internal` entry in Play's track list. It does not
write to `qa` when `internal` is absent, or pick one when both exist. Confirm
track identity in Play Console if this guard blocks the run. The job preserves
completed releases verbatim and requires the new version code to be higher. It
refuses to modify an existing draft, a staged or halted release, or conflicting
release summaries. It verifies the whole requested release set in Play's update
response before committing. Commits request `changesNotSentForReview=true` and
`changesInReviewBehavior=ERROR_IF_IN_REVIEW`; there is no fallback to less
restrictive flags.

Only one deployment job for the package runs at a time in this repository. A
GitHub concurrency group can replace older *pending* jobs; it is not a FIFO
queue. A fresh run opens a fresh edit. If the matching draft and exact bundle
already exist, it leaves them alone. A same-version bundle with a different or
unconfirmed digest is a conflict, not a candidate for replacement. No mutating
request is automatically retried. If a commit response was lost, inspect Play
Console before dispatching again with the same tag. If Play rejects the edit,
resolve the reason in the Console; do not strip commit safeguards to force it.

References: [Google WIF setup](https://cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines),
[GitHub OIDC claims](https://docs.github.com/en/actions/reference/security/oidc),
[Play API setup](https://developers.google.com/android-publisher/getting_started),
[Play track edits](https://developers.google.com/android-publisher/tracks),
[release summaries](https://developers.google.com/android-publisher/api-ref/rest/v3/applications.tracks.releases/list),
[commit flags](https://developers.google.com/android-publisher/api-ref/rest/v3/edits/commit)
and [Play edit concurrency](https://developers.google.com/android-publisher/concurrency-considerations).
