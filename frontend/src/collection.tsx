import { AccessHelp, guideFor } from './access'
import { approvalReason, registrationIssue } from './entra'
import {
  DetailOption,
  MethodPicker,
  OrganizationSetup,
  PublisherAccess,
  RegistrationFields,
  RegistrationSetup,
  type SetupPage,
} from './registration'
import { HistoryByTable } from './history'
import { importedRange, matchingSource } from './coverage'
import { useState, useEffect } from 'react'
import { ArrowLeft, ArrowRight, ChevronDown, Download, Info, LoaderCircle } from 'lucide-react'
import {
  api,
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
  draftDevices?: string
  connected: string
  setConnected: (v: string) => void
  error: (s: string) => void
  close: () => void
  start: (scope: Scope, copy: boolean, daily: boolean) => void
  report: Report
  details: boolean
  setDetails: (v: boolean) => void
  signOnly: boolean
  afterConnect?: () => void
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
  draftDevices,
  connected,
  setConnected,
  error,
  close,
  start,
  report,
  details,
  setDetails,
  signOnly,
  afterConnect,
  caseMethod,
  preferred,
  longHistory,
  assess,
}: Props) {
  const [method, selectMethod] = useState(
    () => caseMethod || (localStorage.getItem('method') === 'browser' ? 'browser' : 'windows'),
  )
  const [choose, pickAccount] = useState(false)
  const [setup, setSetup] = useState<SetupPage>('start')
  const [sharedPage, showSharedPage] = useState<'signin' | 'request' | 'admin'>('signin')
  const [approvalIssue, setApprovalIssue] = useState('')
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
  const [publisher, setPublisher] = useState(false)
  const [registrationState, setRegistrationState] = useState<'loading' | 'loaded' | 'failed'>('loading')
  const configured = registrationState === 'loaded'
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
        setPublisher(r.publisher)
        setSetup(r.managed || r.publisher || !registrationIssue(r.tenant, r.client) ? 'signin' : 'start')
        setRegistrationState('loaded')
      })
      .catch(() => {
        if (current) setRegistrationState('failed')
      })
    return () => {
      current = false
    }
  }, [])
  function openShared(page: typeof sharedPage) {
    error('')
    if (page === 'signin') {
      setApprovalIssue('')
      offerHunting(false)
    }
    showSharedPage(page)
  }
  function setupPage(page: SetupPage) {
    error('')
    offerHunting(false)
    setSetup(page)
  }
  const setupOptions = {
    tenant,
    client,
    windows,
    details: requestDetails,
    update: (directory: string, application: string) => {
      error('')
      offerHunting(false)
      setTenant(directory)
      setClient(application)
    },
    change: (native: boolean) => {
      error('')
      selectMethod(native ? 'windows' : 'browser')
    },
    wantDetails,
  }
  const fromImport = draftDevices !== undefined
  const [devices, setDevices] = useState(draftDevices ?? '')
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
  const selectedTables = tables.filter((t) => !excluded.includes(t))
  const [preset, setPeriod] = useState(fromImport ? 0 : longHistory ? 180 : 1)
  const period = customDays ? days : preset
  const [draft] = useState(() => (fromImport ? importedRange(report, Date.now()) : undefined))
  const [from, setFrom] = useState(() => draft?.from ?? localISO(Date.now() - day))
  const [to, setTo] = useState(() => draft?.to ?? localISO(Date.now()))
  const [review, setReview] = useState<{ scope: Scope; plan: Plan }>()
  const onlySource = review && matchingSource(review.plan)
  useEffect(() => {
    const dialog = document.querySelector('dialog')
    dialog?.scrollTo(0, 0)
    const heading = dialog?.querySelector<HTMLElement>('.collector h3')
    if (heading) {
      heading.tabIndex = -1
      heading.focus({ preventScroll: true })
    }
  }, [step, setup, sharedPage, configured])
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
        if (!configured || signing || (!managed && setup !== 'signin')) return
        const issue = registrationIssue(tenant, client)
        if (issue) {
          error(issue)
          return
        }
        const directory = tenant.trim().toLowerCase()
        const application = client.trim().toLowerCase()
        setSigning(true)
        setConnected(
          await api.Connect(directory, application, withDetails, windows && choose ? 'choose' : method),
        )
        setDetails(withDetails)
        wantDetails(withDetails)
        localStorage.setItem('method', method)
        if (remember && !managed && !publisher) {
          localStorage.setItem('directory', directory)
          localStorage.setItem('application', application)
        } else if (!publisher) {
          localStorage.removeItem('directory')
          localStorage.removeItem('application')
        }
        if (signOnly) {
          close()
          afterConnect?.()
          return
        }
        move(1)
      } else if (step === 1) {
        const until = period ? Math.floor(Date.now() / 1000) * 1000 : inputDate(to)
        if (!selectedTables.length) {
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
          Tables: selectedTables,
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
        if (review.plan.CanQueue || review.plan.Checks.some((c) => !c.Issue)) start(review.scope, copy, daily)
      }
    } catch (ex) {
      const signal = guideFor(message(ex))
      const reason = step === 0 && publisher && signal && approvalReason(signal.code)
      if (reason) {
        setApprovalIssue(reason)
        showSharedPage('request')
        offerHunting(withDetails && signal.code !== 'AADSTS700016')
        return
      }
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
  if (step === 0 && !connected && !configured) {
    return registrationState === 'failed' ? (
      <p role="alert">
        Unable to load the application registration. Close this window and try again. If the issue continues,
        ask IT to check your installation.
      </p>
    ) : (
      <p role="status">Checking for an existing registration…</p>
    )
  }
  if (step === 0 && !connected && publisher && sharedPage !== 'signin') {
    return (
      <div className="collector">
        <OrganizationSetup
          key={sharedPage}
          page={sharedPage}
          open={openShared}
          client={client}
          details={requestDetails}
          reason={approvalIssue}
          huntingOnly={fallback}
          retry={(includeDetails) => {
            openShared('signin')
            wantDetails(includeDetails)
            void next(includeDetails)
          }}
        />
      </div>
    )
  }
  if (step === 0 && !connected && !managed && !publisher && setup !== 'signin') {
    return (
      <form
        className="collector"
        onChange={() => error('')}
        onSubmit={(e) => {
          e.preventDefault()
          if (setup !== 'register') return
          const issue = registrationIssue(tenant, client)
          if (issue) error(issue)
          else setupPage('permissions')
        }}
      >
        <RegistrationSetup
          {...setupOptions}
          page={setup}
          go={setupPage}
          close={close}
          reconnect={!!caseMethod}
        />
      </form>
    )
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
              {!managed && !publisher && (
                <button
                  className="link setup-link"
                  type="button"
                  disabled={signing}
                  onClick={() => setupPage('start')}
                >
                  <ArrowLeft /> Setup options and IT help
                </button>
              )}
              <MethodPicker {...setupOptions} disabled={signing} />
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
              {publisher ? (
                <PublisherAccess open={openShared} disabled={signing} />
              ) : managed ? (
                <p className="notice">
                  Your organization has configured the directory and application for this installation.
                </p>
              ) : (
                <>
                  <RegistrationFields {...setupOptions} disabled={signing} />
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
              <DetailOption {...setupOptions} disabled={signing} />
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
            {fromImport && (
              <p className="notice">
                Review the targets and UTC range before selecting <b>Check sources</b>.{' '}
                {!draftDevices && 'No device names were found. Enter the intended devices. '}
                {draft?.from
                  ? 'The dates cover the first through last observed minutes. Widen the range if the export was filtered.'
                  : 'Enter a date range. The import has missing or future dates.'}
              </p>
            )}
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
                  <input
                    required
                    type="datetime-local"
                    step="any"
                    value={to}
                    onChange={(e) => setTo(e.target.value)}
                  />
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
                  Activity tables · {selectedTables.length} of {tables.length} selected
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
            {tables.length > 0 && (selectedTables.length !== tables.length || !alerts) && (
              <p className="notice">
                {selectedTables.length === 1 && selectedTables[0] === 'DeviceProcessEvents'
                  ? 'Only process activity is selected' + (alerts ? ' plus alert evidence.' : '.')
                  : 'Some sources are excluded.'}{' '}
                <button
                  type="button"
                  className="link"
                  onClick={() => {
                    exclude([])
                    includeAlerts(true)
                  }}
                >
                  Include all tables and alert evidence
                </button>
              </p>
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
          {onlySource && (
            <p className="notice">
              <b>Only {onlySource} returned matches.</b>{' '}
              {onlySource === 'DeviceProcessEvents' && 'Expect a process-only timeline. '}
              Check the table results below or go back to change the selection and dates.
            </p>
          )}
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
          {review.plan.CanQueue && (
            <p className="notice">
              Graph is temporarily unavailable. Queue this request to collect available intervals now and
              automatically retry temporary failures while connected. Track progress in Investigations. Access
              and retention errors still need review.
            </p>
          )}
          {!review.plan.CanQueue &&
            review.plan.Checks.some((c) => c.Issue) &&
            review.plan.Checks.some((c) => !c.Issue) && (
              <p className="notice">
                Only successful intervals will run. Failed checks remain in Coverage. After access is
                restored, choose Retry gaps in Investigations.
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
          {!review.plan.CanQueue && review.plan.Checks.every((c) => c.Issue) && (
            <p className="problem">
              No source responded successfully. Go back to change the range, permissions or workspace.
            </p>
          )}

          <p>
            The app retries throttled ranges automatically, then checks every selected table by UTC day and
            collects missing records where possible. Follow each pass in Coverage. Hunting tables and the
            Defender portal timeline have different coverage.
            {review.scope.Archive && ' Archive checks and retries may incur additional workspace charges.'}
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
            (step === 2 && !review?.plan.CanQueue && !!review?.plan.Checks.every((c) => c.Issue))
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
              {review?.plan.CanQueue
                ? 'Queue collection'
                : review?.plan.Checks.some((v) => v.Issue) && review.plan.Checks.some((v) => !v.Issue)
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
