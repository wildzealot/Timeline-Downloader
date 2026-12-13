import { AccessHelp, guideFor } from './access'
import { HistoryByTable } from './history'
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
import {
  api,
  GUID,
  registration,
  type Assessment,
  inputDate,
  localISO,
  message,
  num,
  utc,
  type Scope,
  type Plan,
  type Report,
} from './api'

type Props = {
  connected: string
  setConnected: (v: string) => void
  error: (s: string) => void
  close: () => void
  start: (scope: Scope, copy: boolean, daily: boolean) => void
  report: Report
  details: boolean
  setDetails: (v: boolean) => void
  signOnly: boolean
  caseMethod: 'windows' | 'browser' | ''
  preferred: boolean
  longHistory: boolean
  assess: (a?: Assessment) => void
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
  caseMethod,
  preferred,
  longHistory,
  assess,
}: Props) {
  const [method, selectMethod] = useState(
    () => caseMethod || (localStorage.getItem('method') === 'browser' ? 'browser' : 'windows'),
  )
  const [choose, pickAccount] = useState(false)
  const [copied, copyRedirect] = useState(false)
  const windows = method === 'windows'
  const [after, changeAfter] = useState(30)
  const [customAfter, setCustomAfter] = useState(45)
  const [days, setDays] = useState(45)
  const [customDays, editDays] = useState(false)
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
  const [daily, setDaily] = useState(false)
  const [copy, extraCopy] = useState(false)
  const [signing, setSigning] = useState(false)
  const [tenant, setTenant] = useState('')
  const [client, setClient] = useState('')
  const [managed, lock] = useState(false)
  const [configured, configure] = useState(false)
  const [fallback, offerHunting] = useState(false)
  useEffect(() => {
    let current = true
    api
      .Registration()
      .then((ids) => {
        if (!current) return
        const r = registration(ids)
        setTenant(r.tenant)
        setClient(r.client)
        lock(r.managed)
        configure(true)
      })
      .catch(() => {
        if (current) error('Unable to load the application registration. Close this window and try again.')
      })
    return () => {
      current = false
    }
  }, [error])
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
  const [preset, setPeriod] = useState(longHistory ? 180 : 1)
  const period = customDays ? days : preset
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
  async function next(withDetails = requestDetails) {
    offerHunting(false)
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
          await api.Connect(tenant.trim(), client.trim(), withDetails, windows && choose ? 'choose' : method),
        )
        setDetails(withDetails)
        wantDetails(withDetails)
        localStorage.setItem('method', method)
        if (remember && !managed) {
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
          ArchiveAfter: wider && archive ? after || customAfter : 0,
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
        assess(undefined)
        const plan = await api.Plan(scope)
        assess({
          plan,
          when: Date.now(),
          targets: scope.Devices.length + scope.Accounts.length,
          end: scope.To,
        })
        scope.Boundary = plan.Boundary
        setDaily(false)
        setReview({ scope, plan })
        move(2)
      } else if (review) {
        if (review.plan.Checks.some((c) => !c.Issue)) start(review.scope, copy, daily)
      }
    } catch (ex) {
      const signal = guideFor(message(ex))
      offerHunting(
        step === 0 &&
          withDetails &&
          !!signal &&
          [
            'AADSTS65001',
            'AADSTS65004',
            'AADSTS90094',
            'AADSTS650057',
            'HTTP 403',
            'Sign-in incomplete',
          ].includes(signal.code),
      )
      error(message(ex))
    } finally {
      setSigning(false)
    }
  }
  const wider = period > 1 || (!period && Date.now() - inputDate(from) > day)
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
                  try {
                    await api.Disconnect()
                  } catch (ex) {
                    error(message(ex))
                  }
                  setConnected('')
                  setDetails(false)
                }}
              >
                Disconnect
              </button>
            </div>
          ) : (
            <>
              {fallback && (
                <div className="notice">
                  Optional details need additional consent. You can still request hunting access and
                  AlertEvidence.
                  <button type="button" disabled={signing} onClick={() => void next(false)}>
                    Try hunting only
                  </button>
                </div>
              )}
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
              {caseMethod && method !== caseMethod && (
                <p className="notice" role="status">
                  To update this case, choose{' '}
                  {caseMethod === 'browser' ? 'Default browser' : 'Windows sign-in'}. You can use either
                  method for a new collection.
                </p>
              )}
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
              {managed ? (
                <p className="notice">
                  Your organization has configured the directory and application for this installation.
                </p>
              ) : (
                <>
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
                      Ask your administrator for the two IDs on the Overview page of your organization’s
                      Microsoft Entra app registration. These IDs are public identifiers. Keep passwords,
                      secrets, tokens and cookies out of this app. If your approved client supports multiple
                      organizations, enter <code>organizations</code> in the directory field to use your
                      Microsoft directory.
                    </p>
                    <p>
                      Ask IT to add the following redirect URI under Mobile and desktop applications for{' '}
                      {windows ? 'Windows sign-in' : 'the default browser'}. Your user also needs Defender
                      hunting access and consent for the permissions below.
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
                </>
              )}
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
              <select
                value={customDays ? -1 : period}
                onChange={(e) => {
                  const n = +e.target.value
                  editDays(n === -1)
                  if (n !== -1) setPeriod(n)
                }}
              >
                {[1, 7, 14, 30, 90, 180, 0].map((d) => (
                  <option key={d} value={d}>
                    {d === 1 ? 'Last 24 hours' : d ? 'Last ' + d + ' days' : 'Custom range'}
                  </option>
                ))}
                <option value={-1}>Choose number of days</option>
              </select>
            </label>
            {customDays && (
              <label>
                Days to check
                <input
                  required
                  min={1}
                  max={180}
                  type="number"
                  value={days || ''}
                  onChange={(e) => setDays(+e.target.value)}
                />
              </label>
            )}
            {!period && !customDays && (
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
                  History source
                  <select disabled={signing} value={archive} onChange={(e) => setArchive(e.target.value)}>
                    <option value="">Automatic · Microsoft Graph</option>
                    <option value="logs">Log Analytics workspace</option>
                    <option value="lake">Sentinel data lake · experimental</option>
                  </select>
                </label>
                {archive && (
                  <>
                    <label>
                      Start workspace history
                      <select value={after} onChange={(e) => changeAfter(+e.target.value)}>
                        <option value={30}>After 30 days · standard hunting</option>
                        <option value={90}>After 90 days · extended hunting</option>
                        <option value={0}>Choose the boundary</option>
                      </select>
                    </label>
                    {!after && (
                      <label>
                        Use workspace for data older than this many days
                        <input
                          required
                          min={1}
                          max={179}
                          type="number"
                          value={customAfter || ''}
                          onChange={(e) => setCustomAfter(+e.target.value)}
                        />
                      </label>
                    )}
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
              Coverage depends on your account and each table. Automatic checks Graph without requiring a
              workspace ID. If Graph rejects a date range, the app checks smaller intervals. Empty intervals
              cannot establish retention. Short device names can match multiple domains.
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
          {!review.plan.Checks.some((c) => c.Issue) && Date.now() - review.scope.To <= 28 * day && (
            <>
              <label className="check">
                <input type="checkbox" checked={daily} onChange={(e) => setDaily(e.target.checked)} />
                Add new activity daily while this case is open
              </label>
              {daily && (
                <p>
                  Updates start in 24 hours after a successful collection. Keep this case open and stay
                  connected. The app saves encrypted snapshots. Manage updates in Investigations.
                </p>
              )}
            </>
          )}
          <h3>Source checks · {num(review.plan.Checks.reduce((sum, c) => sum + c.Rows, 0))} matches</h3>
          {review.plan.Checks.reduce((sum, c) => sum + c.Rows, 0) > 250000 && (
            <p className="notice">
              This is a large in-memory investigation. Consider fewer tables or devices to reduce memory use.
            </p>
          )}
          {review.plan.Checks.some((c) => c.Issue) && review.scope.To - review.scope.From > 30 * day && (
            <button
              type="button"
              onClick={() => {
                editDays(false)
                setPeriod(30)
                setArchive('')
                move(1)
              }}
            >
              Review the last 30 days only
            </button>
          )}
          <AccessHelp issues={review.plan.Checks.map((c) => c.Issue)} />
          {review.plan.Checks.some((c) => c.Issue) && review.plan.Checks.some((c) => !c.Issue) && (
            <p className="notice">
              Only successful intervals will run. Failed checks remain in Coverage. After access is restored,
              choose Retry gaps in Investigations.
            </p>
          )}
          <HistoryByTable checks={review.plan.Checks} end={review.scope.To} inspect />
          <details>
            <summary>
              <ChevronDown />
              Compare date ranges
            </summary>
            <HistoryReview plan={review.plan} />
          </details>
          {review.plan.Checks.every((c) => c.Issue) && (
            <p className="problem">
              No source responded successfully. Go back to change the range, permissions or workspace.
            </p>
          )}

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
          disabled={
            signing ||
            (step === 0 && !configured) ||
            (step === 2 && !!review?.plan.Checks.every((c) => c.Issue))
          }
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
              {review?.plan.Checks.some((v) => v.Issue) && review.plan.Checks.some((v) => !v.Issue)
                ? 'Collect available intervals'
                : 'Start collection'}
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
