import { useEffect, useState } from 'react'
import {
  CircleCheck,
  CircleHelp,
  CircleAlert,
  RefreshCw,
  History,
  ArrowRight,
  Monitor,
  KeyRound,
} from 'lucide-react'
import { api, registration, type Assessment, type Environment } from './api'
import { registrationIssue } from './entra'
import { AccessHelp } from './access'
import { HistoryByTable } from './history'

type State = 'ok' | 'unknown' | 'attention'
function Result({
  state,
  title,
  status,
  children,
}: {
  state: State
  title: string
  status: string
  children: string
}) {
  const Icon = state === 'ok' ? CircleCheck : state === 'attention' ? CircleAlert : CircleHelp
  return (
    <div className={'readiness-row ' + state}>
      <Icon aria-hidden="true" />
      <div>
        <div className="line">
          <strong>{title}</strong>
          <b>{status}</b>
        </div>
        <small>{children}</small>
      </div>
    </div>
  )
}

type Props = {
  connected: string
  assessment?: Assessment
  history: () => void
  setup: () => void
  open: () => void
  help: () => void
}
export function Readiness({ connected, assessment, history, setup, open, help }: Props) {
  const [version, recheck] = useState(0)
  const [failed, fail] = useState(false)
  const [config, set] = useState<{ env: Environment; identified: boolean; publisher: boolean }>()
  useEffect(() => {
    let current = true
    set(undefined)
    fail(false)
    Promise.all([api.Readiness(), api.Registration()])
      .then(([env, ids]) => {
        if (!current) return
        const { tenant, client, publisher } = registration(ids)
        set({ env, identified: !registrationIssue(tenant, client), publisher })
      })
      .catch(() => {
        if (current) fail(true)
      })
    return () => {
      current = false
    }
  }, [connected, version])
  const env = config?.env
  const results = assessment?.plan.Checks ?? []
  const hunting = results.filter((v) => v.Provider === 'Graph hunting')
  const passed = hunting.filter((v) => !v.Issue)
  const ok = results.filter((v) => !v.Issue)
  const available = ok.filter((v) => v.Rows > 0).length
  return (
    <div className="sheets ready-sheets">
      <section className="panel sheet">
        <div className="line">
          <h2>Environment checks</h2>
          <button onClick={() => recheck((v) => v + 1)} disabled={!env && !failed}>
            <RefreshCw />
            Recheck PC
          </button>
        </div>
        <p>Local checks run without contacting Microsoft. Recheck after a change to this PC.</p>
        {!env && (
          <p role="status">
            {failed ? 'Could not complete the local checks. Try again.' : 'Checking local components…'}
          </p>
        )}
        {env && (
          <>
            <h3>
              <Monitor />
              This PC
            </h3>
            <Result title="Investigation workspace" status="Available" state="ok">
              Browse the sample, inspect events and review local files without signing in.
            </Result>
            <Result
              title="Encrypted case storage"
              status={env.Storage ? 'Verified' : 'Check access'}
              state={env.Storage ? 'ok' : 'attention'}
            >
              {env.Storage
                ? 'A temporary case was encrypted, reopened and removed under your Windows profile.'
                : 'Live collection needs a writable Collections folder and Windows data protection. Ask IT to check profile access.'}
            </Result>
            <Result
              title="Windows sign-in component"
              status={env.Helper ? 'Included' : 'Missing'}
              state={env.Helper ? 'ok' : 'attention'}
            >
              {env.Helper
                ? 'The helper is present. Sign in to test the broker and your organization’s policies.'
                : 'Request the complete package. Browser sign-in is also available if your organization permits it.'}
            </Result>
            {env.StoreBuild ? (
              <Result
                title="Package origin"
                status={env.StoreOrigin ? 'Microsoft Store' : 'Unconfirmed'}
                state={env.StoreOrigin ? 'ok' : 'attention'}
              >
                {env.StoreOrigin
                  ? 'Windows identifies this installation as a Microsoft Store package. Your organization controls which apps you can use.'
                  : 'Windows could not confirm a Microsoft Store installation. Verify the installation source with IT before using work data.'}
              </Result>
            ) : (
              <Result
                title="Application signature"
                status={
                  env.Signature === 'verified'
                    ? 'Verified locally'
                    : env.Signature === 'unsigned'
                      ? 'Unsigned'
                      : 'Unverified'
                }
                state={env.Signature === 'verified' ? 'ok' : 'attention'}
              >
                {env.Signature === 'verified'
                  ? 'Windows verified the executable using cached trust. Your organization still controls deployment.'
                  : 'If your organization requires signed software, request a trusted build from IT before use.'}
              </Result>
            )}
            <h3>
              <KeyRound />
              Microsoft access
            </h3>
            <Result
              title="Entra registration"
              status={
                env.Managed
                  ? 'Managed'
                  : config?.publisher
                    ? 'Built in'
                    : config?.identified
                      ? 'IDs supplied'
                      : env.Connected
                        ? 'In session'
                        : 'IDs needed'
              }
              state={config?.identified || env.Connected ? 'ok' : 'unknown'}
            >
              {env.Managed
                ? 'Your organization configured the directory and client for this installation.'
                : config?.publisher
                  ? 'Microsoft identifies your directory at sign-in. An administrator must approve the shared Timeline Downloader app. Use Check sources to verify data access.'
                  : config?.identified
                    ? 'The IDs have valid formats. Only Microsoft can confirm registration and consent.'
                    : env.Connected
                      ? 'Connected for this session. Public IDs have not been saved.'
                      : 'Your organization registers Timeline Downloader once. Use the setup guide to enter the IDs, ask IT or register the desktop app.'}
            </Result>
            {config?.publisher && !env.Connected && (
              <button onClick={setup}>
                Sign in with a work account <ArrowRight />
              </button>
            )}
            {!env.Managed && !config?.publisher && !env.Connected && !config?.identified && (
              <button onClick={setup}>
                Set up Timeline Downloader <ArrowRight />
              </button>
            )}
            <Result
              title="Advanced hunting"
              status={
                !env.Connected
                  ? 'Sign in'
                  : !hunting.length
                    ? 'Check sources'
                    : !passed.length
                      ? 'Unavailable'
                      : passed.length < hunting.length
                        ? 'Partial'
                        : 'Checked'
              }
              state={
                !env.Connected || !hunting.length
                  ? 'unknown'
                  : passed.length === hunting.length
                    ? 'ok'
                    : 'attention'
              }
            >
              {env.Connected
                ? 'Source checks apply only to your selected tables, targets and dates.'
                : 'Requires delegated ThreatHunting.Read.All, admin consent and Defender permissions for the selected data.'}
            </Result>
            <Result
              title="Alert and incident details"
              status={env.Details ? 'Requested' : 'Optional'}
              state="unknown"
            >
              {env.Details
                ? 'Access is verified when linked details are requested during collection.'
                : 'Hunting can include AlertEvidence independently. Linked details need SecurityAlert.Read.All and SecurityIncident.Read.All.'}
            </Result>
          </>
        )}
      </section>
      <section className="panel sheet">
        <h2>History and access</h2>
        <p>
          Select a device or account to check up to 180 days. Review counts and dates before downloading
          events.
        </p>
        <div className="actions">
          <button className="primary" onClick={history}>
            <History />
            Check 180-day history
          </button>
          <button onClick={help}>
            Access guide
            <ArrowRight />
          </button>
        </div>
        {assessment && results.length ? (
          <>
            <h3>Latest source check</h3>
            <small>
              {new Date(assessment.when).toISOString().slice(0, 19).replace('T', ' ')} UTC ·{' '}
              {assessment.targets} {assessment.targets === 1 ? 'target' : 'targets'} · Current session
            </small>
            <p>
              {available} intervals with matches · {ok.length - available} empty ·{' '}
              {results.length - ok.length} failed
            </p>
            <AccessHelp issues={results.map((c) => c.Issue)} />
            <HistoryByTable checks={results} end={assessment.end} inspect />
          </>
        ) : (
          <>
            <h3>Before you collect</h3>
            <ol className="ready-list">
              <li>
                <strong>Connect your work account</strong>
                <p>Use your approved Entra desktop app. Microsoft handles any sign-in prompts.</p>
              </li>
              <li>
                <strong>Choose the targets and tables</strong>
                <p>
                  Keep the automatic source to check Graph without entering a workspace. Choose Check sources
                  to run the queries.
                </p>
              </li>
              <li>
                <strong>Review the oldest match for each table</strong>
                <p>
                  The app checks recent activity separately from days 31–90 and 91–180. You can close the
                  review without collecting.
                </p>
              </li>
            </ol>
          </>
        )}
        <h3>Build a longer history</h3>
        <p>
          Enable daily updates while the case is open. With Windows sign-in, you can also schedule an
          encrypted copy in Investigations. It can update while the app is closed and you are signed in to
          Windows.
        </p>
        <button onClick={open}>
          Open Investigations
          <ArrowRight />
        </button>
      </section>
    </div>
  )
}
