import { useState, type ClipboardEvent } from 'react'
import {
  ArrowLeft,
  ArrowRight,
  Building2,
  Check,
  ChevronDown,
  Copy,
  ExternalLink,
  Globe,
  IdCard,
  LoaderCircle,
  Mail,
  Monitor,
} from 'lucide-react'
import { api } from './api'
import {
  accessRequest,
  guideURL,
  handoff,
  neededScopes,
  parseHandoff,
  publisherGuide,
  publisherRequest,
  publicID,
  redirectURI,
  registrationIssue,
} from './entra'
import './registration.css'

export type SetupPage = 'start' | 'signin' | 'request' | 'register' | 'permissions'
type IDs = {
  tenant: string
  client: string
  update: (tenant: string, client: string) => void
}
type Method = {
  windows: boolean
  change: (windows: boolean) => void
}
type Options = Method & {
  details: boolean
  wantDetails: (value: boolean) => void
}

function SetupLink({ page }: { page: 'entra' | 'guide' | 'publisher' }) {
  const [failed, fail] = useState(false)
  const [label, url] = {
    entra: ['Open Microsoft Entra', 'https://entra.microsoft.com/'],
    guide: ['Open automated setup guide', guideURL],
    publisher: ['View administrator guide', publisherGuide],
  }[page]
  return (
    <>
      <button
        type="button"
        className="link"
        onClick={() => void api.OpenSetupPage(page).catch(() => fail(true))}
      >
        {label} <ExternalLink />
      </button>
      {failed && <p role="alert">Open {url} in your browser.</p>}
    </>
  )
}

function CopyText({ text, label }: { text: string; label: string }) {
  const [result, set] = useState<{ text: string; copied: boolean }>()
  const copied = result?.text === text && result.copied
  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      set({ text, copied: true })
    } catch {
      set({ text, copied: false })
    }
  }
  return (
    <div className="setup-copy">
      <button type="button" disabled={!text} onClick={copy}>
        {copied ? <Check /> : <Copy />} {label}
      </button>
      {copied && <small role="status">Copied. Nothing was sent.</small>}
      {result?.text === text && !result.copied && (
        <label>
          Select the text and press Ctrl+C
          <textarea readOnly rows={4} value={text} onFocus={(e) => e.currentTarget.select()} />
        </label>
      )}
    </div>
  )
}

type SharedPage = 'signin' | 'request' | 'admin'

export function PublisherAccess({ open, disabled }: { open: (page: SharedPage) => void; disabled: boolean }) {
  return (
    <div className="publisher-access">
      <strong>First time connecting?</strong>
      <p>
        Sign in with your work account. Microsoft finds your organization automatically. If approval is
        needed, your administrator can add Timeline Downloader to Entra once for your team.
      </p>
      <div className="publisher-actions">
        <button type="button" disabled={disabled} onClick={() => open('request')}>
          <Mail /> Ask IT for access
        </button>
        <button className="link" type="button" disabled={disabled} onClick={() => open('admin')}>
          <Building2 /> Set up my organization
        </button>
      </div>
    </div>
  )
}

const reviewMessages = {
  returned:
    'Microsoft returned from review. Sign in separately with your analyst account and use Check sources to verify access.',
  declined: 'Microsoft returned an error or a declined request. Review the decision with IT before retrying.',
  incomplete: 'Microsoft did not confirm the review. Check Enterprise applications in Entra before retrying.',
  timeout: 'The review window expired. Check the decision in Entra before starting another review.',
  cancelled:
    'Stopped waiting. Close the Microsoft tab if you are finished. Decisions already made in Entra still apply.',
}

export function OrganizationSetup({
  page,
  open,
  client,
  details,
  reason,
  retry,
  huntingOnly,
}: {
  page: Exclude<SharedPage, 'signin'>
  open: (page: SharedPage) => void
  client: string
  details: boolean
  reason: string
  retry: (details: boolean) => void
  huntingOnly: boolean
}) {
  const [authorized, confirm] = useState(false)
  const [waiting, wait] = useState(false)
  const [response, setResponse] = useState('')
  const [returned, setReturned] = useState(false)
  async function review() {
    if (!authorized || waiting) return
    wait(true)
    setResponse('')
    try {
      const result = await api.ReviewOrganization(details)
      setResponse(reviewMessages[result] || reviewMessages.incomplete)
      setReturned(result === 'returned')
    } catch {
      setResponse(
        'Could not open or complete Microsoft review. Follow the administrator guide to check Entra.',
      )
    } finally {
      confirm(false)
      wait(false)
    }
  }
  const note = publisherRequest(details)
  if (page === 'request') {
    return (
      <section className="registration-setup organization-setup">
        <h3>{reason ? 'Check organization access' : 'Ask IT for access'}</h3>
        {reason && (
          <p role="alert" className="notice">
            {reason}
          </p>
        )}
        <ol>
          <li>
            If Microsoft offers <b>Request approval</b>, submit your request there.
          </li>
          <li>Otherwise, send the note below to your Entra administrator through your IT help desk.</li>
          <li>
            After approval, sign in again and use <b>Check sources</b> to test your Defender access.
          </li>
        </ol>
        {huntingOnly && (
          <p className="notice">
            Optional alert details may need more permissions.{' '}
            <button type="button" onClick={() => retry(false)}>
              Try hunting only
            </button>
          </p>
        )}
        <label>
          Request preview
          <textarea readOnly rows={5} value={note} />
        </label>
        <CopyText text={note} label="Copy request for IT" />
        <button type="button" className="link" onClick={() => open('admin')}>
          <Building2 /> I’m an administrator
        </button>
        <footer>
          <button type="button" onClick={() => open('signin')}>
            <ArrowLeft /> Back
          </button>
          <button type="button" className="primary" onClick={() => retry(details)}>
            {reason ? 'Try sign-in again' : 'Sign in'} <ArrowRight />
          </button>
        </footer>
      </section>
    )
  }
  return (
    <section className="registration-setup organization-setup">
      <h3>Set up my organization</h3>
      <p>
        For Entra administrators. First approval adds <strong>Timeline Downloader</strong> to Enterprise
        applications. Your team can then sign in without creating a registration or entering IDs.
      </p>
      <div className="setup-automation">
        <strong>Read-only access on behalf of signed-in users</strong>
        <ul>
          {neededScopes(details).map((scope, i) => (
            <li key={scope}>
              {['Defender hunting', 'Alert details', 'Linked incidents'][i]} · <code>{scope}</code>
            </li>
          ))}
        </ul>
        <strong>Public application ID</strong>
        <code className="approval-id">{client}</code>
        <SetupLink page="publisher" />
      </div>
      <p>
        Compare the ID with your approved release. Microsoft opens in your default browser for the
        administrator’s home organization. Check the organization, publisher and permissions before accepting.
        Stop if they differ or your policy blocks the publisher.
      </p>
      {waiting && (
        <p role="status" className="notice">
          <LoaderCircle className="spin" /> Waiting for Microsoft. Return here after review.
        </p>
      )}
      {response && (
        <p role="status" className="notice">
          {response}
        </p>
      )}
      {!waiting && !returned && (
        <label className="check">
          <input type="checkbox" checked={authorized} onChange={(e) => confirm(e.target.checked)} />
          I’m authorized to review organization-wide consent.
        </label>
      )}
      <footer>
        {waiting ? (
          <button type="button" onClick={() => void api.Cancel()}>
            Stop waiting
          </button>
        ) : returned ? (
          <button type="button" className="primary" onClick={() => open('signin')}>
            Return to sign-in <ArrowRight />
          </button>
        ) : (
          <>
            <button type="button" onClick={() => open('signin')}>
              <ArrowLeft /> Back
            </button>
            <button type="button" disabled={!authorized} className="primary" onClick={review}>
              Review in Microsoft <ExternalLink />
            </button>
          </>
        )}
      </footer>
    </section>
  )
}

export function MethodPicker({ windows, change, disabled }: Method & { disabled?: boolean }) {
  return (
    <div className="auth-methods" role="group" aria-label="Sign-in method">
      <button type="button" disabled={disabled} aria-pressed={windows} onClick={() => change(true)}>
        <Monitor /> Windows sign-in
      </button>
      <button type="button" disabled={disabled} aria-pressed={!windows} onClick={() => change(false)}>
        <Globe /> Default browser
      </button>
    </div>
  )
}

export function DetailOption({
  details,
  wantDetails,
  disabled,
}: Pick<Options, 'details' | 'wantDetails'> & { disabled?: boolean }) {
  return (
    <>
      <label className="check">
        <input
          type="checkbox"
          checked={details}
          disabled={disabled}
          onChange={(e) => wantDetails(e.target.checked)}
        />
        Include Graph alert details and linked incidents
      </label>
      {details && (
        <p>
          Also requires delegated SecurityAlert.Read.All and SecurityIncident.Read.All. Leave this off for a
          first hunting test.
        </p>
      )}
    </>
  )
}

function Redirect({ windows, client }: { windows: boolean; client: string }) {
  const uri = redirectURI(windows, client)
  return uri ? (
    <div className="setup-redirect">
      <code>{uri}</code>
      <CopyText text={uri} label="Copy redirect URI" />
    </div>
  ) : (
    <p>Enter the approved Application (client) ID to generate the Windows redirect URI.</p>
  )
}

export function RegistrationFields({
  tenant,
  client,
  update,
  disabled,
  windows,
  settingUp,
}: IDs & { disabled?: boolean; windows: boolean; settingUp?: boolean }) {
  const [notice, setNotice] = useState('')
  function paste(e: ClipboardEvent<HTMLInputElement>) {
    const text = e.clipboardData.getData('text/plain')
    e.preventDefault()
    const pair = parseHandoff(text)
    if (pair) {
      update(pair.tenant, pair.client)
      setNotice('Filled both IDs. Compare them with the approved registration before continuing.')
      return
    }
    const value = text.trim()
    const directory = e.currentTarget.name === 'directory'
    if (publicID(value) || (directory && value === 'organizations')) {
      update(directory ? value : tenant, directory ? client : value)
      setNotice('')
    } else {
      update(directory ? '' : tenant, directory ? client : '')
      setNotice(
        'Paste one public ID or the two labeled lines from IT. Keep credentials and other text out of these fields.',
      )
    }
  }
  const issue = tenant && client && registrationIssue(tenant, client)
  return (
    <div className="registration-fields">
      <p>
        {settingUp
          ? 'Copy these two values from Overview. Skip Object ID.'
          : 'Use the IDs for Timeline Downloader from your organization. Paste both labeled lines from IT into either field to fill the pair.'}
      </p>
      <label>
        Directory (tenant) ID
        <input
          name="directory"
          required
          maxLength={36}
          autoComplete="off"
          spellCheck={false}
          disabled={disabled}
          value={tenant}
          onChange={(e) => {
            setNotice('')
            update(e.target.value, client)
          }}
          onPaste={paste}
          placeholder="Your organization’s directory ID"
        />
      </label>
      <label>
        Application (client) ID
        <input
          name="application"
          required
          maxLength={36}
          autoComplete="off"
          spellCheck={false}
          disabled={disabled}
          value={client}
          onChange={(e) => {
            setNotice('')
            update(tenant, e.target.value)
          }}
          onPaste={paste}
          placeholder="Timeline Downloader’s application ID"
        />
      </label>
      {(issue || notice) && (
        <p role="status" className={issue ? 'bad' : 'setup-note'}>
          {issue || notice}
        </p>
      )}
      {!settingUp && (
        <details>
          <summary>
            <ChevronDown />
            Where do I find these IDs?
          </summary>
          <p>
            Open Entra ID → App registrations → All applications. Find the approved Timeline Downloader
            registration and copy both IDs from Overview. The Object ID, a Defender app ID and your email
            address cannot be used here.
          </p>
          <SetupLink page="entra" />
          <p>
            Only use <code>organizations</code> in the directory field if IT approved a multitenant client. An
            administrator can check this redirect under Authentication → Mobile and desktop applications.
          </p>
          <Redirect windows={windows} client={client} />
        </details>
      )}
    </div>
  )
}

type SetupProps = IDs &
  Options & {
    page: Exclude<SetupPage, 'signin'>
    go: (page: SetupPage) => void
    close: () => void
    reconnect: boolean
  }

export function RegistrationSetup({ page, go, close, reconnect, ...config }: SetupProps) {
  const { tenant, client, windows, details } = config
  const first = page === 'start'
  return (
    <div className="registration-setup">
      {first && (
        <>
          <h3>Connect to Microsoft Defender</h3>
          <p>
            Your organization registers <strong>Timeline Downloader</strong> once in Microsoft Entra. This
            lets you use your work account to read Defender XDR Advanced Hunting through Microsoft Graph.
          </p>
          {reconnect && (
            <p className="notice">
              To resume a saved case, use the original registration and work account. A new registration is
              for new collections.
            </p>
          )}
          <div className="setup-options">
            <button type="button" onClick={() => go('signin')}>
              <IdCard />
              <span>
                <strong>I have the two IDs</strong>
                <small>Enter or paste the Directory (tenant) ID and Application (client) ID from IT.</small>
              </span>
              <ArrowRight />
            </button>
            <button type="button" onClick={() => go('request')}>
              <Mail />
              <span>
                <strong>Ask IT for access</strong>
                <small>Prepare a request if you’re unsure what your organization approved.</small>
              </span>
              <ArrowRight />
            </button>
            <button type="button" onClick={() => go('register')}>
              <Building2 />
              <span>
                <strong>Register Timeline Downloader</strong>
                <small>For authorized administrators. Check for an existing app or set one up.</small>
              </span>
              <ArrowRight />
            </button>
          </div>
          <p className="setup-note">
            You’ll choose devices or users after sign-in. Sample data and local imports work without
            registration.
          </p>
        </>
      )}
      {page === 'request' && (
        <>
          <h3>Ask IT for access</h3>
          <p>
            Copy this request into your internal support channel. It includes the sign-in method and
            permissions you choose. It excludes your IDs, account and case data.
          </p>
          <MethodPicker {...config} />
          <DetailOption {...config} />
          <label>
            Request preview
            <textarea readOnly rows={7} value={accessRequest(windows, details)} />
          </label>
          <CopyText text={accessRequest(windows, details)} label="Copy request for IT" />
          <p className="setup-note">
            When IT replies, use the approved IDs on the sign-in screen. Never send passwords, tokens, cookies
            or client secrets.
          </p>
        </>
      )}
      {page === 'register' && (
        <>
          <h3>Find or register Timeline Downloader</h3>
          <p>Only continue if you’re authorized to manage app registrations for your organization.</p>
          <div className="setup-automation">
            <strong>Automate a new registration</strong>
            <p>
              The optional PowerShell helper checks the directory and prepares one desktop app. An
              administrator reviews consent in Entra.
            </p>
            <SetupLink page="guide" />
          </div>
          <ol>
            <li>
              In the correct directory, go to <strong>Entra ID → App registrations → All applications</strong>
              . Check for an existing approved Timeline Downloader registration with IT.
            </li>
            <li>
              If none exists and you’re authorized, select <strong>New registration</strong>. Name it{' '}
              <strong>Timeline Downloader</strong>, choose accounts in this directory only and select{' '}
              <strong>Register</strong>. Add the redirect in the next step.
            </li>
          </ol>
          <SetupLink page="entra" />
          <RegistrationFields {...config} settingUp />
        </>
      )}
      {page === 'permissions' && (
        <>
          <h3>Configure the desktop app</h3>
          <p>
            Review the approved registration in Entra. These instructions update as you change the sign-in
            method and optional permissions.
          </p>
          <SetupLink page="entra" />
          <MethodPicker {...config} />
          <strong>1. Add the desktop redirect</strong>
          <p>
            Open Authentication → Add a platform → Mobile and desktop applications. Add this URI if missing
            and save.
          </p>
          <Redirect windows={windows} client={client} />
          <strong>2. Review delegated permissions</strong>
          <p>Choose API permissions → Add a permission → Microsoft Graph → Delegated permissions.</p>
          <DetailOption {...config} />
          <ul>
            {neededScopes(details).map((scope) => (
              <li key={scope}>
                <code>{scope}</code>
              </li>
            ))}
          </ul>
          <p>
            Have an authorized administrator review all permissions and grant admin consent for this
            directory. Confirm the analyst has access to the Defender tables and devices.
          </p>
          <strong>3. Share the approved IDs</strong>
          <p>
            After approval, send these two lines internally with the selected sign-in method. Analysts can
            paste both into either ID field.
          </p>
          <pre>{handoff(tenant, client)}</pre>
          <CopyText label="Copy both IDs" text={handoff(tenant, client)} />
          <p className="setup-note">
            These steps do not verify consent. Sign in and use Check sources to test access.
          </p>
        </>
      )}
      <footer>
        <button
          type="button"
          onClick={() => (first ? close() : go(page === 'permissions' ? 'register' : 'start'))}
        >
          {first ? (
            'Cancel'
          ) : (
            <>
              <ArrowLeft />
              Back
            </>
          )}
        </button>
        {!first &&
          (page === 'register' ? (
            <button type="submit" className="primary">
              Configure access <ArrowRight />
            </button>
          ) : (
            <button type="button" className="primary" onClick={() => go('signin')}>
              {page === 'request' ? 'Enter IDs' : 'Go to sign-in'}
              <ArrowRight />
            </button>
          ))}
      </footer>
    </div>
  )
}
