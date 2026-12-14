[Timeline Downloader](../README.md) / Maintainers

# SignPath workflow reference (inactive)

The project is using the [Microsoft Store submission process](STORE.md). SignPath enrollment is unavailable. These instructions document the existing workflow for future maintainers. A real signing run needs a Foundation-approved project, an approved certificate and a dedicated submitter account. The public 0.6.0 Preview 1 files remain unsigned. Existing downloads are never replaced by this workflow.

## 1. Apply once

Read the [SignPath Foundation conditions](https://signpath.org/terms) and complete the [free open-source application](https://signpath.org/apply). Use your own name, a monitored email and the correct discovery channel. Confirm the maintainer type and role assignments with the Foundation. Keep work information and tenant data out of the application.

- Use [this repository](https://github.com/wildzealot/Timeline-Downloader) for the project homepage. The [downloads and policy](https://github.com/wildzealot/Timeline-Downloader#downloads-and-code-signing-policy) and [privacy policy](PRIVACY.md) are public.
- Identify the desktop adaptation and its [upstream source](../README.md#credits). Explain the read-only investigation workflow and its limitations. Ask the Foundation to review the adapted code and eligibility.
- Provide verifiable evidence specific to this project, such as [release history](https://github.com/wildzealot/Timeline-Downloader/releases) and [GitHub Actions runs](https://github.com/wildzealot/Timeline-Downloader/actions). Download counters include verification traffic and cannot establish independent adoption.
- Only agree to the conduct and data-processing terms if you accept them. The separate marketing preference is optional.

## 2. Connect the approved project

Follow the Foundation's onboarding instructions and enable multi-factor authentication on both accounts. Use the [SignPath GitHub integration](https://docs.signpath.io/trusted-build-systems/github) with GitHub.com as the trusted build system. If requested, install the [SignPath GitHub App](https://github.com/apps/signpath) for **wildzealot/Timeline-Downloader** only.

1. In the approved [SignPath project](https://docs.signpath.io/projects), link this repository. Use the approved signing policy with origin verification, GitHub-hosted runners and manual review. Restrict signing to this project and its `main` branch. Assign the maintainer as approver.
2. Ask SignPath to configure or approve the two [artifact configurations](https://docs.signpath.io/artifact-configuration/syntax) below. The slugs must match exactly. The workflow supplies the four-part version from `wails.json`.

   | Artifact configuration slug | File to import | Content of the GitHub artifact |
   | --- | --- | --- |
   | `windows-helper` | [windows-helper.xml](../.signpath/windows-helper.xml) | Timeline.SignIn.exe |
   | `windows-desktop` | [windows-desktop.xml](../.signpath/windows-desktop.xml) | Timeline-Downloader.exe |

3. Assign a [dedicated CI user](https://docs.signpath.io/users/) as a **submitter only** on that policy. Keep the approval role on your human account.
4. In GitHub, open **Settings → Environments → signpath**. Verify that the only allowed deployment branch is `main`. Add the following values to this environment. The organization ID and slugs come from SignPath. They are unrelated to your Defender tenant or Entra application ID.

   | Type | Name | Value |
   | --- | --- | --- |
   | Environment variable | `SIGNPATH_ORGANIZATION_ID` | SignPath organization ID |
   | Environment variable | `SIGNPATH_PROJECT_SLUG` | Approved project slug |
   | Environment variable | `SIGNPATH_POLICY_SLUG` | Approved release policy slug |
   | Environment secret | `SIGNPATH_API_TOKEN` | API token of the dedicated submitter |

   Transfer the token directly from SignPath to the GitHub environment secret. Keep it out of source files, terminal arguments, messages and logs. No certificate file or private key is needed on GitHub.

## 3. Run a release

Open [Actions → SignPath Windows release](https://github.com/wildzealot/Timeline-Downloader/actions/workflows/windows-signpath.yml). Choose **Run workflow**, select `main` and choose a mode.

| Mode | Result |
| --- | --- |
| `rehearse` | Default. Builds both programs, exercises signature rejection, verifies the archive and tests publication decisions offline. No SignPath request, release or tag. |
| `signed-draft` | Requests two signatures, verifies them and creates a draft prerelease. Use this for the first approved run. |
| `signed-prerelease` | Performs the same checks and publishes the verified prerelease automatically. |

Watch the run. For a signing run, review the repository, branch, commit, filename, version and build in SignPath before approving each request. The workflow waits up to two hours for each.

1. Approve **Timeline.SignIn.exe** first. The desktop job verifies this signed helper, runs its offline test and embeds it.
2. Approve **Timeline-Downloader.exe** from the same commit. The verification job compares both Windows program digests with the original build, verifies the publisher and timestamps and confirms the signed helper is embedded byte for byte.
3. The release job checks the main branch and proposed tag before and after uploading the executable, ZIP and checksum manifest to a draft. It checks each uploaded digest against the local build. In automatic mode it publishes the verified draft by its GitHub release ID. It then rechecks the public release ID, tag, revision and all three digests. For a signed draft, review the successful run, draft notes and current main revision before selecting **Publish release** on GitHub.

Each signed preview receives a new tag such as `v0.6.0-preview.signed.2`. A declined request or a failed check before publication stops the release. Keep a failed draft unpublished. Resolve the issue and start a **new workflow run** on the current main commit. Reviewers should decline stale or unexpected requests. If a check fails after publication, the files may already be public. Inspect the release and its hashes immediately before distributing any links.

To test the release decisions locally, run `./scripts/Test-SignPathRelease.ps1` in PowerShell 7. The same tests run on the verification runner. They use temporary files, simulated signature results and simulated GitHub responses. They never sign a binary, create a tag or contact a release service. The first live run still needs SignPath approval.

## What stays separate

The [unsigned preview workflow](../.github/workflows/windows-preview.yml) is for testing. It cannot use the SignPath integration to publish a signed release. The [private managed build](ADMIN.md#build-a-signed-managed-installer) remains a separate organization-controlled process. Do not submit enterprise-specific binaries to the Foundation.
