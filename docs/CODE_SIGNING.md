[Timeline Downloader](../README.md) / Releases

# Code signing policy

The existing **0.6.0 Preview 1** download is **unsigned**. This project is seeking approval for free signing through SignPath Foundation. No current download should be treated as signed on the basis of this policy.

## Publisher and maintainers

For future releases identified as SignPath-signed, the provider attribution will be “Free code signing provided by [SignPath.io](https://signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).”

| Responsibility | Person or system |
| --- | --- |
| Author and committer | [wildzealot](https://github.com/wildzealot) |
| Reviewer of external contributions | [wildzealot](https://github.com/wildzealot) |
| Human signing approver | [wildzealot](https://github.com/wildzealot) |
| Request submission | The project's GitHub Actions workflow through a dedicated SignPath CI user after enrollment |

Anyone entrusted with these roles must use multi-factor authentication for GitHub and SignPath. External contributions require maintainer review. Signing requires human approval in SignPath. The automation account may only request signing. Approval by the Foundation is subject to its [conditions](https://signpath.org/terms).

## How a signed preview is built

The [Windows signing workflow](../.github/workflows/windows-signpath.yml) builds the sign-in helper and desktop executable from this repository on GitHub-hosted Windows runners. They use the same product name and version. The helper must be signed and verified before embedding it. A second request covers the desktop executable. Both approvals must refer to the same source commit.

The release checks verify Windows trust, timestamps, publisher identity, program digests and the embedded helper. Only a successful signed run can create a signed draft or publish a signed prerelease. The separate preview workflow is for unsigned testing. Private enterprise packages follow their own [organization-specific signing process](ADMIN.md#build-a-signed-managed-installer).

## Verify a download

1. Open [GitHub Releases](https://github.com/wildzealot/Timeline-Downloader/releases). Check the release label and source revision. Signed previews identify the publisher in their notes.
2. Compare your file's SHA-256 with the matching entry in `SHA256SUMS.txt`. In PowerShell, use `Get-FileHash .\Timeline-Downloader.exe -Algorithm SHA256`. A matching checksum checks file integrity. Verify publisher identity separately.
3. In Windows, right-click the executable and select **Properties → Digital Signatures → Details**. For a SignPath release, expect a valid signature from **SignPath Foundation**. If the signature is absent, invalid or unexpected, stop and check the release notes and your organization's approval policy.

[Privacy policy](PRIVACY.md) · [Signing and release instructions](SIGNING.md) · [Source and credits](../README.md#credits)
