// Keep setup text separate from case data and Microsoft sign-in.
const guid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const empty = '00000000-0000-0000-0000-000000000000'
const graph = '00000003-0000-0000-c000-000000000000'
export const guideURL = 'https://github.com/wildzealot/Timeline-Downloader/blob/main/docs/ENTRA.md'
export const publisherGuide =
  'https://github.com/wildzealot/Timeline-Downloader/blob/main/docs/PUBLISHER.md#customer-administrators'

export function publicID(value: string) {
  return guid.test(value) && value !== empty
}

export function registrationIssue(tenant: string, client: string) {
  const directory = tenant.trim().toLowerCase()
  const app = client.trim().toLowerCase()
  if (directory !== 'organizations' && !publicID(directory)) {
    return 'Enter the Directory (tenant) ID from the approved registration’s Overview page.'
  }
  if (!publicID(app) || app === graph) {
    return 'Enter the Application (client) ID assigned to Timeline Downloader on Overview. Microsoft Graph is the data service.'
  }
  if (directory === app)
    return 'The directory and application IDs must be different. Copy both values from Overview.'
  return ''
}

export function redirectURI(windows: boolean, client: string) {
  if (!windows) return 'http://localhost'
  const id = client.trim().toLowerCase()
  return publicID(id) && id !== graph ? 'ms-appx-web://Microsoft.AAD.BrokerPlugin/' + id : ''
}

export function handoff(tenant: string, client: string) {
  if (registrationIssue(tenant, client)) return ''
  return (
    'Directory (tenant) ID = ' +
    tenant.trim().toLowerCase() +
    '\nApplication (client) ID = ' +
    client.trim().toLowerCase()
  )
}

// Only accept the two labeled public IDs. No free-form clipboard scans, URLs,
// tokens, object IDs, additional fields or implicit changes to permissions.
export function parseHandoff(text: string) {
  if (text.length > 256) return
  const lines = text.trim().split(/\r?\n/)
  if (lines.length !== 2) return
  const tenant = /^Directory \(tenant\) ID\s*[:=]\s*(\S+)$/i.exec(lines[0].trim())?.[1].toLowerCase()
  const client = /^Application \(client\) ID\s*[:=]\s*(\S+)$/i.exec(lines[1].trim())?.[1].toLowerCase()
  if (tenant && client && !registrationIssue(tenant, client)) return { tenant, client }
}

export function neededScopes(details: boolean) {
  return details
    ? ['ThreatHunting.Read.All', 'SecurityAlert.Read.All', 'SecurityIncident.Read.All']
    : ['ThreatHunting.Read.All']
}

export function approvalReason(code: string) {
  switch (code) {
    case 'AADSTS65001':
    case 'AADSTS90094':
      return 'Microsoft requires approval for the requested access.'
    case 'AADSTS65004':
      return 'Consent was declined. Check with IT before trying again.'
    case 'AADSTS700016':
      return 'Microsoft couldn’t find this app in the selected directory. Check your work account and ask IT to confirm the app is approved.'
    default:
      return ''
  }
}

export function publisherRequest(details: boolean) {
  return [
    'Please review the shared Timeline Downloader enterprise application for read-only Defender XDR access.',
    'On your own approved installation, select New collection → Set up my organization. ' +
      (details
        ? 'For these optional permissions, select Include Graph alert details and linked incidents before opening setup. '
        : '') +
      'Compare the public client ID with the publisher guide and verify the organization and permissions on Microsoft’s page. Entra adds the enterprise app on first approval.',
    'Please check administrator consent for delegated Microsoft Graph ' +
      neededScopes(details).join(', ') +
      ', any required user assignment and my Defender roles and device scope.',
    publisherGuide,
  ].join('\n\n')
}

export function accessRequest(windows: boolean, details: boolean) {
  const method = windows ? 'Windows sign-in' : 'default browser sign-in'
  const redirect = windows
    ? 'ms-appx-web://Microsoft.AAD.BrokerPlugin/{client_id} (replace {client_id} with the Application ID)'
    : 'http://localhost'
  return [
    'Please check whether Timeline Downloader is approved for read-only Defender XDR Advanced Hunting and confirm the desktop app and sign-in helper are allowed.',
    'Please reuse the approved Entra desktop registration if available. Otherwise, review the setup guide before registering Timeline Downloader for our organization.',
    'For ' + method + ', configure the Mobile and desktop applications redirect ' + redirect + '.',
    'Please review admin consent for delegated Microsoft Graph ' +
      neededScopes(details).join(', ') +
      ' and verify my Defender access for the approved scope.',
    'If approved, send the Directory (tenant) ID and Application (client) ID internally. No secrets or credentials are needed.',
    guideURL,
  ].join('\n\n')
}
