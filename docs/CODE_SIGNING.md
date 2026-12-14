[Timeline Downloader](../README.md) / Releases

# Code signing policy

**[0.6.0 Preview 2](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.6.0-preview.2) is unsigned.** A Microsoft Store submission is in preparation. No Store release has been certified. Existing GitHub downloads retain their original signatures and checksums.

## Pick the right distribution channel

| Channel | How to verify it |
| --- | --- |
| Microsoft Store | After publication, install from the listing approved by your organization. Under **Readiness → Package origin**, look for **Microsoft Store**. If Windows cannot confirm the origin, check with IT before using work data. |
| Managed installation | Your organization signs both executables and the MSIX. Follow its [deployment and verification instructions](ADMIN.md#build-a-signed-managed-installer). |
| GitHub preview | Use the checks below and follow your organization's policy on unsigned programs. |

Microsoft [signs a Store MSIX after certification](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/code-signing-options). A local rehearsal report, the upload file and the public GitHub executable do not establish Store origin. Store approval does not grant permission to run software on managed machines or access Microsoft Defender data.

## How releases are prepared

[wildzealot](https://github.com/wildzealot) reviews contributions and prepares submissions. The [Store workflow](../.github/workflows/windows-store.yml) runs offline package checks using a temporary identity after downloading build dependencies. It can upload a test report only. The maintainer checks the [reserved identity, package and listing](STORE.md) and approves the submission in Partner Center. This project has no active SignPath enrollment. The [SignPath workflow](SIGNING.md) remains for reference.

## Verify a GitHub download

1. Open [Releases](https://github.com/wildzealot/Timeline-Downloader/releases) and check the version, source revision and stated signing status.
2. In PowerShell, run `Get-FileHash .\Timeline-Downloader.exe -Algorithm SHA256` and compare the result with the same filename in that release's `SHA256SUMS.txt`. The checksum checks file integrity. Verify publisher identity separately.
3. For a release described as signed, open **Properties → Digital Signatures → Details** in Windows. If the signature is missing, invalid or from an unexpected publisher, stop and consult IT.

[Privacy policy](PRIVACY.md) · [Source and credits](../README.md#credits)
