[Timeline Downloader](../README.md) / Microsoft Store

# Prepare a Microsoft Store submission

**Status** — the 0.8.2 x64 packaging rehearsal and the executable's [offline checks](OFFLINE.md) passed. The rehearsal uses a disposable identity and produces no submission package. Registration, name reservation, installed-app testing, submission and Microsoft certification still require the publisher. The GitHub release is unsigned.

## 1. Register once

1. Go to [Microsoft Store Developer](https://storedeveloper.microsoft.com/) and select **Get started for free**. Microsoft's [new registration flow](https://learn.microsoft.com/en-us/windows/apps/publish/partner-center/open-a-developer-account?tabs=individual) has no registration fee for either account type. If you see a charge, stop and check that you started there.
2. Choose **Individual** only for an independent personal project outside your business, trade or profession. Use a personal Microsoft account. For professional distribution or publication on behalf of an organization, choose **Company** with the appropriate authorization. A free download alone does not determine eligibility. Microsoft does not convert an Individual account to Company later.
3. Complete Microsoft's identity verification yourself. The individual flow may ask for a government ID and selfie on a phone. Review your publisher profile, public display name and developer agreement. Keep documents, sign-in codes and credentials inside Microsoft's flow.
4. Select **Go to Partner Center dashboard**. Choose the same account. If **Apps & games** is missing, allow about five minutes, refresh and open [Apps & games](https://aka.ms/submitwindowsapp). Follow any outstanding verification prompts.

## 2. Reserve the product name

1. In **Apps & games**, choose **New product → MSIX or PWA app**. The project builds a Windows desktop MSIX.
2. Enter **Timeline Downloader** and select **Check availability**. If unavailable, decide on a distinct name you have the right to use. Review the app title, screenshots and listing before proceeding under a different name.
3. Select **Reserve product name**. Record the exact spelling and date. Microsoft releases unused [reservations after three months](https://learn.microsoft.com/en-us/windows/apps/publish/publish-your-app/msix/reserve-your-apps-name). Reservation alone does not publish the app.

## 3. Copy the four public values

Open the reserved product, then **Product management → Product identity**. Copy the three [manifest values](https://learn.microsoft.com/en-us/windows/apps/publish/view-app-identity-details) exactly, plus the reserved name from step 2.

| Where to look | Field in the build file |
| --- | --- |
| Reserved product name, including spaces | `DisplayName` |
| `Package/Identity/Name` | `Name` |
| `Package/Identity/Publisher` including the full `CN=` prefix | `Publisher` |
| `Package/Properties/PublisherDisplayName` | `PublisherDisplayName` |

**You can stop here and give the build maintainer just those four values.** No Store ID, package family name, work tenant ID, client ID, password, token, certificate or photo ID is needed for packaging.

## 4. Build and check the upload

Use a clean checkout on Windows x64, the [build prerequisites](REFERENCE.md#build-and-release) and Windows SDK 10.0.19041 or later with x64 MakeAppx. In PowerShell 7.4 or newer, run the following from the repository root.

### Rehearse without an account

```powershell
./scripts/Build.ps1 -StoreRehearsal
./scripts/Test-Store.ps1
```

The [Microsoft Store rehearsal](https://github.com/wildzealot/Timeline-Downloader/actions/workflows/windows-store.yml) action runs the same checks manually. The only retained Store output is `release/store-rehearsal/verification.json`. The test identity cannot be used for submission. No app is installed and no signing or publishing service is invoked.

### Build with the reserved identity

Copy the [template](store-identity.example.json) once to `store-identity.local.json` at the repository root. Replace the sample values with the four values above. The local file is ignored by Git. The build rejects placeholders, unknown or repeated fields, private signing settings and tenant-specific builds.

```powershell
./scripts/Build.ps1 -StoreIdentity ./store-identity.local.json
```

The default build includes [shared work-account sign-in](PUBLISHER.md). Compare the public application ID in `verification.json` with the approved registration. Use the same options for rehearsal and submission. For a separate publisher, specify `-PublisherClientId` with its own approved public ID. To require an organization-owned registration, use `-OrganizationSetup`. Store product identity remains separate from Microsoft Entra.

The script runs the app tests, builds the desktop app and Windows sign-in helper, validates the manifest, reopens the MSIX, compares each staged file and checks that the final app accepts its companion without signing in. Compare the identity in `verification.json` with Partner Center. Only Microsoft can confirm ownership and availability.

Use the new **.msix** in `release/store/<version>/` for [Partner Center upload](https://learn.microsoft.com/en-us/windows/apps/publish/publish-your-app/msix/upload-app-packages). Keep the verification report and SHA-256 file for your records. Keep the unsigned upload out of end-user downloads. Microsoft [signs the package after certification](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/code-signing-options).

The first Store package uses **1.0.0.0**. The app's internal version is **0.8.4**. For updates increase one of the first three fields in [store-version.txt](../build/windows/store-version.txt). Keep the first positive and the fourth at zero per [Store version rules](https://learn.microsoft.com/en-us/windows/apps/publish/publish-your-app/package-version-numbering?pivots=store-installer-msix). Preserve the reserved identity.

## 5. Review before submission

- Follow the [Store readiness checklist](https://learn.microsoft.com/en-us/windows/apps/publish/store-readiness-checklist) on an authorized clean Windows test device. Test install, launch, keyboard and screen reader access, the offline sample, updates and removal. Run the Windows App Certification Kit. A successful build rehearsal covers only packaging and offline behavior.
- Check WebView2 and **Readiness**. Use an approved test tenant for [sign-in, historical coverage and schedules](VALIDATION.md). Verify scheduled updates across an MSIX upgrade because Windows can change the app's installation path. Stop and recreate affected schedules through the app.
- Open the reserved product and start a submission. Review availability, free pricing, age ratings, privacy, accessibility declarations, the [listing and reviewer notes](STORE_LISTING.md), screenshots and the restricted capability explanation. Upload the MSIX under **Packages**. Resolve validation errors and review the requested publication timing before confirming submission yourself.
- After certification, verify a clean Store install and **Readiness → Package origin**. Obtain organizational approval before testing on managed devices. The Store does not change tenant consent, retention or workplace policies.

[Code signing policy](CODE_SIGNING.md) · [Privacy](PRIVACY.md) · [Managed deployments](ADMIN.md)
