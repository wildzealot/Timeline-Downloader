import { AccessHelp, issueSummary } from './access'
import { useState, useEffect } from 'react'
import {
  ArrowLeft,
  ArrowRight,
  ChevronDown,
  Download,
  Info,
  LoaderCircle,
  Monitor,
  Globe,
  Copy,
  Check,
} from 'lucide-react'
import { api, inputDate, localISO, message, num, utc, type Scope, type Plan, type Report } from './api'

type Props = {
  connected: string
  setConnected: (v: string) => void
  error: (s: string) => void
  close: () => void
  start: (scope: Scope, copy: boolean) => void
  report: Report
  details: boolean
  setDetails: (v: boolean) => void
  signOnly: boolean
  preferred: boolean
}
function split(s: string) {
  return [
    ...new Set(
      s
        .split(/[\s,;]+/)
        .filter(Boolean)
        .map((v) => v.toLowerCase()),
    ),
  ]
}
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const day = 86400000

function HistoryReview({ plan }: { plan: Plan }) {
  const byRange = new Map<string, Plan['Checks']>()
  for (const v of plan.Checks) {
    const id = v.Provider + v.From + v.To
    if (!byRange.has(id)) byRange.set(id, [])
    byRange.get(id)!.push(v)
  }
  return (
    <div className="history-review">
      {Array.from(byRange.entries()).map(([id, items]) => {
        const found = items.filter((x) => x.Rows > 0 && !x.Issue)
        const missing = items.filter((x) => x.Issue).length
        const empty = items.length - found.length - missing
        const oldest = found
          .map((x) => x.First)
          .filter(Boolean)
          .sort((a, b) => Date.parse(a) - Date.parse(b))[0]
        const first = items[0]
        return (
          <div key={id} className={found.length ? 'observed' : 'uncertain'}>
            <b>
              {first.From.slice(0, 10)} – {first.To.slice(0, 10)} UTC
            </b>
            <span>
              {first.Provider} · {found.length} with matches · {empty} empty · {missing} failed
            </span>
            <span>
              {oldest
                ? 'Earliest match ' + utc(oldest) + ' UTC'
                : found.length
                  ? 'Source returned matching records.'
                  : 'No history confirmed for this interval.'}
            </span>
          </div>
        )
      })}
    </div>
  )
}

export function Collection({
  connected,
  setConnected,
  error,
  close,
  start,
  report,
  details,
  setDetails,
  signOnly,
  preferred,
}: Props) {
  const [method, selectMethod] = useState(() =>
    localStorage.getItem('method') === 'browser' ? 'browser' : 'windows',
  )
  const [choose, pickAccount] = useState(false)
  const [copied, copyRedirect] = useState(false)
  const windows = method === 'windows'
  const [after, changeAfter] = useState(30)
  const [step, setStep] = useState(connected && !signOnly ? 1 : 0)
  const [requestDetails, wantDetails] = useState(preferred || details)
  const [alerts, includeAlerts] = useState(true)
  const [archive, setArchive] = useState('')
  const [workspace, setWorkspace] = useState('')
  const [lake, setLake] = useState('')
  const [excluded, exclude] = useState<string[]>([])
  const [remember, setRemember] = useState(true)
  const [progress, setProgress] = useState('')
  useEffect(
    () =>
      window.runtime.EventsOn('progress', (v) =>
        setProgress(v.Name + ' · ' + (v.Done + 1) + ' / ' + v.Total),
      ),
    [],
  )
  const [copy, extraCopy] = useState(false)
  const [signing, setSigning] = useState(false)
  const [tenant, setTenant] = useState(() => localStorage.getItem('directory') || '')
  const [client, setClient] = useState(() => localStorage.getItem('application') || '')
  useEffect(() => {
    void api
      .Registration()
      .then(([t, c]) => {
        setTenant((v) => v || t)
        setClient((v) => v || c)
      })
      .catch(() => {})
  }, [])
  const redirect = windows
    ? 'ms-appx-web://Microsoft.AAD.BrokerPlugin/' + (GUID.test(client.trim()) ? client.trim() : '{client_id}')
    : 'http://localhost'
  const [devices, setDevices] = useState('')
  const [users, setUsers] = useState('')
  const tables = [
    ...(devices.trim()
      ? [
          'DeviceProcessEvents',
          'DeviceNetworkEvents',
          'DeviceFileEvents',
          'DeviceLogonEvents',
          'DeviceRegistryEvents',
          'DeviceImageLoadEvents',
          'DeviceEvents',
        ]
      : []),
    ...(users.trim()
      ? [
          'IdentityLogonEvents',
          'IdentityDirectoryEvents',
          'IdentityQueryEvents',
          'EntraIdSignInEvents',
          'CloudAppEvents',
        ]
      : []),
  ]
  const [period, setPeriod] = useState(1)
  const [from, setFrom] = useState(() => localISO(Date.now() - day))
  const [to, setTo] = useState(() => localISO(Date.now()))
  const [review, setReview] = useState<{ scope: Scope; plan: Plan }>()
  useEffect(() => {
    document.querySelector('dialog')?.scrollTo(0, 0)
  }, [step])
  function move(n: number) {
    error('')
    setStep(n)
  }
  async function next() {
    error('')
    try {
      if (step === 0) {
        if (connected) {
          if (signOnly) {
            close()
            return
          }
          move(1)
          return
        }
        if ((tenant.trim() !== 'organizations' && !GUID.test(tenant.trim())) || !GUID.test(client.trim())) {
          error(
            'Use the Directory (tenant) ID and Application (client) ID from the approved Entra registration. Open “Where do I find these IDs?” for setup help.',
          )
          return
        }
        setSigning(true)
        setConnected(
          await api.Connect(
            tenant.trim(),
            client.trim(),
            requestDetails,
            windows && choose ? 'choose' : method,
          ),
        )
        setDetails(requestDetails)
        localStorage.setItem('method', method)
        if (remember) {
          localStorage.setItem('directory', tenant.trim())
          localStorage.setItem('application', client.trim())
        } else {
          localStorage.removeItem('directory')
          localStorage.removeItem('application')
        }
        if (signOnly) {
          close()
          return
        }
        move(1)
      } else if (step === 1) {
        const until = period ? Math.floor(Date.now() / 1000) * 1000 : inputDate(to)
        const selected = tables.filter((t) => !excluded.includes(t))
        if (!selected.length) {
          error('Enter a device or user and include at least one activity table.')
          return
        }
        const scope: Scope = {
          Archive: wider ? archive : '',
          ArchiveAfter: wider && archive ? (beyond90 ? after : 30) : 0,
          Workspace: wider && archive ? workspace.trim() : '',
          Lake: wider && archive === 'lake' ? lake.trim() : '',
          Alerts: alerts,
          Details: details && alerts,
          Extended: true,
          Tables: selected,
          Boundary: 0,
          Devices: split(devices),
          Accounts: split(users),
          From: period ? until - period * day : inputDate(from),
          To: until,
        }
        setSigning(true)
        setProgress('')
        const plan = await api.Plan(scope)
        scope.Boundary = plan.Boundary
        setReview({ scope, plan })
        move(2)
      } else if (review) {
        start(review.scope, copy)
      }
    } catch (ex) {
      error(message(ex))
    } finally {
      setSigning(false)
    }
  }
  const beyond90 = period > 90 || (!period && Date.now() - inputDate(from) > 90 * day + 60000)
  const wider = period > 30 || (!period && Date.now() - inputDate(from) > 30 * day)
  return (
    <form
      className="collector"
      onChange={() => error('')}
      onSubmit={(e) => {
        e.preventDefault()
        void next()
      }}
    >
      {!signOnly && (
        <div className="steps">
          {['Connect', 'Scope', 'Review'].map((label, i) => (
            <div
              key={label}
              aria-current={i === step ? 'step' : undefined}
              className={i <= step ? 'done' : ''}
            >
              <b>{i + 1}</b>
              {label}
            </div>
          ))}
        </div>
      )}
      {step === 0 && (
        <>
          <h3>Connect to Microsoft Defender</h3>
          {connected ? (
            <div className="notice">
              Connected as {connected}{' '}
              <button
                type="button"
                className="link"
                onClick={async () => {
                  await api.Disconnect()
                  setConnected('')
                  setDetails(false)
                }}
              >
                Disconnect
              </button>
            </div>
          ) : (
            <>
              <div className="auth-methods">
                <button
                  type="button"
                  disabled={signing}
                  aria-pressed={windows}
                  onClick={() => {
                    error('')
                    selectMethod('windows')
                    copyRedirect(false)
                  }}
                >
                  <Monitor />
                  Windows sign-in
                </button>
                <button
                  type="button"
                  disabled={signing}
                  aria-pressed={!windows}
                  onClick={() => {
                    error('')
                    selectMethod('browser')
                    copyRedirect(false)
                  }}
                >
                  <Globe />
                  Default browser
                </button>
              </div>
              <p>
                {windows
                  ? 'Use your Windows work account. Microsoft may ask you to verify your identity.'
                  : 'Use your regular browser to sign in with a work or school account. Private browsing is unnecessary.'}
              </p>
              {windows && (
                <label className="check">
                  <input
                    type="checkbox"
                    disabled={signing}
                    checked={choose}
                    onChange={(e) => pickAccount(e.target.checked)}
                  />
                  Choose a different work account
                </label>
              )}
              <label>
                Directory (tenant) ID
                <input
                  required
                  autoComplete="off"
                  disabled={signing}
                  value={tenant}
                  onChange={(e) => setTenant(e.target.value)}
                  placeholder="e.g. 11111111-2222-3333-4444-555555555555"
                />
              </label>
              <label>
                Application (client) ID
                <input
                  required
                  autoComplete="off"
                  disabled={signing}
                  value={client}
                  onChange={(e) => {
                    setClient(e.target.value)
                    copyRedirect(false)
                  }}
                  placeholder="e.g. aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
                />
              </label>
              <details>
                <summary>
                  <ChevronDown />
                  Where do I find these IDs?
                </summary>
                <p>
                  Ask your administrator for the two IDs on the Overview page of your organization’s Microsoft
                  Entra app registration. These IDs are public identifiers. Keep passwords, secrets, tokens
                  and cookies out of this app. If your approved client supports multiple organizations, enter{' '}
                  <code>organizations</code> in the directory field to use your Microsoft directory.
                </p>
                <p>
                  Ask IT to add the following redirect URI under Mobile and desktop applications for{' '}
                  {windows ? 'Windows sign-in' : 'the default browser'}. Your user also needs Defender hunting
                  access and consent for the permissions below.
                </p>
                <div className="redirect">
                  <code>{redirect}</code>
                  <button
                    type="button"
                    className="icon"
                    aria-label="Copy redirect URI"
                    disabled={windows && !GUID.test(client.trim())}
                    onClick={() =>
                      navigator.clipboard
                        .writeText(redirect)
                        .then(() => copyRedirect(true))
                        .catch(() => error('Select the redirect URI and press Ctrl+C.'))
                    }
                  >
                    {copied ? <Check /> : <Copy />}
                  </button>
                </div>
              </details>
              <label className="check">
                <input
                  type="checkbox"
                  checked={remember}
                  disabled={signing}
                  onChange={(e) => setRemember(e.target.checked)}
                />
                Remember these two public IDs on this PC
              </label>
              <label className="check">
                <input
                  type="checkbox"
                  checked={requestDetails}
                  disabled={signing}
                  onChange={(e) => wantDetails(e.target.checked)}
                />
                Include Graph alert details and linked incidents
              </label>
              {requestDetails && (
                <p>
                  Also requires delegated SecurityAlert.Read.All and SecurityIncident.Read.All. Leave this off
                  to collect hunting evidence alone.
                </p>
              )}
              <div className="hint">
                <Info />
                Requires admin consent for delegated ThreatHunting.Read.All and Defender hunting access.
              </div>
              {signing && (
                <p role="status">
                  {windows
                    ? 'Complete any Microsoft prompt in Windows.'
                    : 'Complete sign-in in your default browser, then return here.'}{' '}
                  The app disconnects when you close it.
                </p>
              )}
            </>
          )}
        </>
      )}
      {step === 1 && (
        <>
          <fieldset disabled={signing}>
            <h3>Choose what to collect</h3>
            <p>
              Signed in as {connected}. Enter up to 100 devices or users, separated by commas or new lines.
            </p>
            <label>
              Devices
              <textarea
                rows={2}
                value={devices}
                onChange={(e) => setDevices(e.target.value)}
                placeholder="Device name, full DNS name or Defender device ID"
              />
            </label>
            <label>
              User accounts
              <textarea
                rows={2}
                value={users}
                onChange={(e) => setUsers(e.target.value)}
                placeholder="alex@example.com or Entra object ID"
              />
            </label>
            <label>
              Time range (UTC)
              <select value={period} onChange={(e) => setPeriod(+e.target.value)}>
                {[1, 7, 14, 30, 90, 180, 0].map((d) => (
                  <option key={d} value={d}>
                    {d === 1 ? 'Last 24 hours' : d ? 'Last ' + d + ' days' : 'Custom range'}
                  </option>
                ))}
              </select>
            </label>
            {!period && (
              <div className="pair">
                <label>
                  From
                  <input
                    required
                    type="datetime-local"
                    value={from}
                    onChange={(e) => setFrom(e.target.value)}
                  />
                </label>
                <label>
                  Until (exclusive)
                  <input required type="datetime-local" value={to} onChange={(e) => setTo(e.target.value)} />
                </label>
              </div>
            )}
            {wider && (
              <>
                <label>
                  History older than 30 days
                  <select disabled={signing} value={archive} onChange={(e) => setArchive(e.target.value)}>
                    <option value="">Automatic · Graph and connected Sentinel analytics</option>
                    <option value="logs">Log Analytics workspace</option>
                    <option value="lake">Sentinel data lake · experimental</option>
                  </select>
                </label>
                {archive && (
                  <>
                    <label>
                      Start workspace history
                      <select
                        value={beyond90 ? after : 30}
                        disabled={!beyond90}
                        onChange={(e) => changeAfter(+e.target.value)}
                      >
                        <option value={30}>After 30 days · standard hunting</option>
                        <option value={90}>After 90 days · extended hunting</option>
                      </select>
                    </label>
                    <label>
                      Workspace ID
                      <input
                        required
                        value={workspace}
                        onChange={(e) => setWorkspace(e.target.value)}
                        placeholder="Workspace GUID"
                      />
                    </label>
                    {archive === 'lake' && (
                      <label>
                        Workspace name
                        <input
                          required
                          value={lake}
                          onChange={(e) => setLake(e.target.value)}
                          placeholder="Workspace name in Sentinel"
                        />
                      </label>
                    )}
                    <p>
                      {archive === 'logs'
                        ? 'Requires Log Analytics API Data.Read and table query access.'
                        : 'Requires Sentinel data lake query access and service consent.'}{' '}
                      Microsoft may request a second sign-in. Workspace queries can incur charges, including
                      the access check.
                    </p>
                  </>
                )}
              </>
            )}
            <label className="check">
              <input type="checkbox" checked={alerts} onChange={(e) => includeAlerts(e.target.checked)} />
              Include alert evidence{details ? ' and linked incidents' : ''}
            </label>
            {tables.length > 0 && (
              <details>
                <summary>
                  <ChevronDown />
                  Activity tables · {tables.filter((t) => !excluded.includes(t)).length} selected
                </summary>
                {tables.map((t) => (
                  <label className="check" key={t}>
                    <input
                      type="checkbox"
                      checked={!excluded.includes(t)}
                      onChange={(e) =>
                        exclude(e.target.checked ? excluded.filter((x) => x !== t) : [...excluded, t])
                      }
                    />
                    {t}
                  </label>
                ))}
              </details>
            )}
            {signing && (
              <p role="status">{progress || 'Checking access. Complete any Microsoft sign-in prompt.'}</p>
            )}
            <p className={wider ? 'notice' : ''}>
              Defender usually retains 30 days of hunting data. Eligible tenants can have 90 days. A 180-day
              request needs previously retained data. The access check queries counts and observed dates for
              the selected targets. Short device names can match multiple domains.
            </p>
          </fieldset>
        </>
      )}
      {step === 2 && review && (
        <>
          <h3>Review collection</h3>
          <p>{connected} · Read-only access</p>
          <dl>
            {review.scope.Devices.length > 0 && (
              <div>
                <dt>Devices</dt>
                <dd>{review.scope.Devices.join(', ')}</dd>
              </div>
            )}
            {review.scope.Accounts.length > 0 && (
              <div>
                <dt>Accounts</dt>
                <dd>{review.scope.Accounts.join(', ')}</dd>
              </div>
            )}
            <div>
              <dt>From (UTC)</dt>
              <dd>{utc(new Date(review.scope.From).toISOString())}</dd>
            </div>
            <div>
              <dt>Until (exclusive)</dt>
              <dd>{utc(new Date(review.scope.To).toISOString())} UTC</dd>
            </div>
            <div>
              <dt>Collection</dt>
              <dd>
                {review.plan.Tables.length} tables · {num(review.plan.Windows)} initial windows
              </dd>
            </div>
          </dl>
          <label className="check">
            <input type="checkbox" checked={copy} onChange={(e) => extraCopy(e.target.checked)} />
            Choose a second location for the encrypted case
          </label>
          <h3>Source checks · {num(review.plan.Checks.reduce((sum, c) => sum + c.Rows, 0))} matches</h3>
          {review.plan.Checks.reduce((sum, c) => sum + c.Rows, 0) > 250000 && (
            <p className="notice">
              This is a large in-memory investigation. Consider fewer tables or devices to reduce memory use.
            </p>
          )}
          <p>
            These counts reflect the selected targets. Empty results cannot establish how much history was
            retained.
          </p>
          <AccessHelp issues={review.plan.Checks.map((c) => c.Issue)} />
          <HistoryReview plan={review.plan} />
          {review.plan.Checks.every((c) => c.Issue) && (
            <p className="problem">
              No source responded successfully. Go back to change the range, permissions or workspace.
            </p>
          )}
          <div className="sources checks">
            {review.plan.Checks.map((v) => (
              <div key={v.Table + v.Provider + v.From}>
                <div className="line">
                  <b>{v.Table}</b>
                  <span>{v.Issue ? 'Unavailable' : num(v.Rows) + ' matches'}</span>
                </div>
                <small>
                  {v.Provider} · {utc(v.From)} – {utc(v.To)} UTC
                </small>
                {v.Issue ? (
                  <small className="bad">{issueSummary(v.Issue)}</small>
                ) : (
                  v.First && (
                    <small>
                      Observed {v.First} – {v.Last}
                    </small>
                  )
                )}
              </div>
            ))}
          </div>
          <p>
            The app compares each window with the service count and splits large requests. Coverage lists any
            gaps. Hunting tables and the Defender portal timeline have different coverage.
          </p>
          <p className="notice">
            {report.Mode === 'Sample data'
              ? 'This replaces the sample and any edits. '
              : 'This replaces the active timeline and any unsaved edits. '}{' '}
            Live results and recovery snapshots are encrypted on this PC. Save the case again after adding
            notes.
          </p>
        </>
      )}
      <footer>
        <button
          type="button"
          onClick={() => {
            if (signing) {
              void api.Cancel()
            } else if (step > 0) {
              move(step - 1)
            } else {
              close()
            }
          }}
        >
          {signing ? (
            step === 0 ? (
              'Cancel sign-in'
            ) : (
              'Stop checking'
            )
          ) : step > 0 ? (
            <>
              <ArrowLeft />
              Back
            </>
          ) : (
            'Cancel'
          )}
        </button>
        <button
          className="primary"
          disabled={signing || (step === 2 && !!review?.plan.Checks.every((c) => c.Issue))}
        >
          {signing ? (
            <>
              <LoaderCircle className="spin" />
              {step === 0 ? (windows ? 'Waiting for Windows' : 'Waiting for browser') : 'Checking sources'}
            </>
          ) : step === 0 && !connected ? (
            <>
              <span className="ms" />
              {windows ? 'Continue with Windows' : 'Sign in with Microsoft'}
            </>
          ) : step === 2 ? (
            <>
              <Download />
              Start collection
            </>
          ) : (
            <>
              {step ? 'Check sources' : signOnly ? 'Done' : 'Continue'}
              <ArrowRight />
            </>
          )}
        </button>
      </footer>
    </form>
  )
}
