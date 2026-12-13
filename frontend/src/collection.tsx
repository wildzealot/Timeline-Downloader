import { useState } from 'react'
import { ArrowLeft, ArrowRight, ChevronDown, Download, Info, LoaderCircle } from 'lucide-react'
import { api, inputDate, localISO, message, num, utc, type Scope, type Plan, type Report } from './api'

type Props = {
  connected: string
  setConnected: (v: string) => void
  error: (s: string) => void
  close: () => void
  start: (scope: Scope) => void
  report: Report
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

export function Collection({ connected, setConnected, error, close, start, report }: Props) {
  const [step, setStep] = useState(connected ? 1 : 0)
  const [signing, setSigning] = useState(false)
  const [tenant, setTenant] = useState('')
  const [client, setClient] = useState('')
  const [devices, setDevices] = useState('')
  const [users, setUsers] = useState('')
  const [period, setPeriod] = useState(1)
  const [from, setFrom] = useState(() => localISO(Date.now() - day))
  const [to, setTo] = useState(() => localISO(Date.now()))
  const [review, setReview] = useState<{ scope: Scope; plan: Plan }>()
  function move(n: number) {
    error('')
    setStep(n)
  }
  async function next() {
    error('')
    try {
      if (step === 0) {
        if (connected) {
          move(1)
          return
        }
        if (!GUID.test(tenant.trim()) || !GUID.test(client.trim())) {
          error('Check both IDs. Each should contain 32 hexadecimal characters and four hyphens.')
          return
        }
        setSigning(true)
        setConnected(await api.Connect(tenant.trim(), client.trim()))
        move(1)
      } else if (step === 1) {
        const until = period ? Math.floor(Date.now() / 1000) * 1000 : inputDate(to)
        const scope = {
          Devices: split(devices),
          Accounts: split(users),
          From: period ? until - period * day : inputDate(from),
          To: until,
        }
        const plan = await api.Plan(scope)
        setReview({ scope, plan })
        move(2)
      } else if (review) {
        start(review.scope)
      }
    } catch (ex) {
      error(message(ex))
    } finally {
      setSigning(false)
    }
  }
  const wider = period > 30 || (!period && Date.now() - inputDate(from) > 30 * day)
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        void next()
      }}
    >
      <div className="steps">
        {['Connect', 'Scope', 'Review'].map((label, i) => (
          <div key={label} aria-current={i === step ? 'step' : undefined} className={i <= step ? 'done' : ''}>
            <b>{i + 1}</b>
            {label}
          </div>
        ))}
      </div>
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
                }}
              >
                Disconnect
              </button>
            </div>
          ) : (
            <>
              <p>Sign in through your browser with your work or school account.</p>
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
                  onChange={(e) => setClient(e.target.value)}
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
                  and cookies out of this app.
                </p>
                <p>
                  For a new registration, choose a single tenant, add a Mobile and desktop applications
                  redirect URI of <code>http://localhost</code>, then grant admin consent for the Microsoft
                  Graph delegated permission below. Your account also needs Defender hunting access.
                </p>
              </details>
              <div className="hint">
                <Info />
                Requires delegated ThreatHunting.Read.All access.
              </div>
              {signing && (
                <p role="status">
                  Complete sign-in in your browser, then return here. Only this session will stay connected.
                </p>
              )}
            </>
          )}
        </>
      )}
      {step === 1 && (
        <>
          <h3>Choose what to collect</h3>
          <p>Signed in as {connected}. Enter up to 100 devices or users, separated by commas or new lines.</p>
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
              {[1, 7, 14, 30, 90, 0].map((d) => (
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
          <p className={wider ? 'notice' : ''}>
            Defender usually retains 30 days of hunting data. Longer searches require eligible retention.
            Short device names can match multiple domains.
          </p>
        </>
      )}
      {step === 2 && review && (
        <>
          <h3>Review collection</h3>
          <p>{connected} · Microsoft Graph</p>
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
          <details>
            <summary>
              <ChevronDown />
              Included tables
            </summary>
            <p>{review.plan.Tables.join(', ')}</p>
          </details>
          <p>
            The app compares each window with the service count and splits large requests. Coverage lists any
            gaps. Hunting tables and the Defender portal timeline have different coverage.
          </p>
          <p className="notice">
            {report.Mode !== 'Sample data' ? 'This will replace your current timeline and bookmarks. ' : ''}
            Results are temporary. Export them before closing the app.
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
            'Cancel sign-in'
          ) : step > 0 ? (
            <>
              <ArrowLeft />
              Back
            </>
          ) : (
            'Cancel'
          )}
        </button>
        <button className="primary" disabled={signing}>
          {signing ? (
            <>
              <LoaderCircle className="spin" />
              Waiting for browser
            </>
          ) : step === 0 && !connected ? (
            <>
              <span className="ms" />
              Sign in with Microsoft
            </>
          ) : step === 2 ? (
            <>
              <Download />
              Start collection
            </>
          ) : (
            <>
              {step ? 'Review' : 'Continue'}
              <ArrowRight />
            </>
          )}
        </button>
      </footer>
    </form>
  )
}
