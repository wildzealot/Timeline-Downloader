import { useState } from 'react'
import { AlertCircle, Check, ChevronDown, Copy } from 'lucide-react'
import catalog from '../../internal/access/guide.json'
import type { Book } from './api'

type Action = { need: string; check: string; ask: string }
type Reason = { title: string; detail: string; ask?: string }
const actions: Record<string, Action> = catalog.actions
const reasons: Record<string, Reason> = catalog.reasons

// Match only complete, catalogued diagnostics. Saved cases and imported files
// can contain arbitrary text. Never copy that text to a support request.
export function guideFor(issue: string) {
  if (!issue || !issue.includes(' · ')) return
  const fields = issue.split(' · ')
  for (let i = 0; i + 2 < fields.length; i++) {
    const service = fields[i]
    const code = fields[i + 1]
    if (!Object.hasOwn(actions, service) || !Object.hasOwn(reasons, code)) continue
    const action = actions[service],
      reason = reasons[code]
    if (fields[i + 2] !== reason.title + '. ' + action.need) continue
    return { service, code, reason, action, key: service + ' · ' + code }
  }
}

type Guide = NonNullable<ReturnType<typeof guideFor>>

function Guidance({ guide }: { guide: Guide }) {
  const { action, reason, key } = guide
  const [copyState, copy] = useState<'idle' | 'done' | 'manual'>('idle')
  const ask = reason.ask || action.ask
  const note = [
    'Timeline Downloader · ' + key,
    reason.title + '. ' + reason.detail,
    'Required access',
    action.need,
    'Review requested',
    ask,
  ].join('\n')
  const doCopy = async () => {
    try {
      await navigator.clipboard.writeText(note)
      copy('done')
    } catch {
      copy('manual')
    }
  }
  return (
    <section className="access-guide" aria-label={key}>
      <div role="alert" className="access-title">
        <AlertCircle />
        <div>
          <strong>{reason.title}</strong>
          <small>{key}</small>
        </div>
      </div>
      <p>{reason.detail}</p>
      <div className="access-steps">
        <div>
          <b>Required access</b>
          {action.need}
        </div>
        <div>
          <b>What you can check</b>
          {action.check}
        </div>
        <div>
          <b>Who can help</b>
          {ask}
        </div>
      </div>
      <div className="access-copy">
        <button type="button" onClick={doCopy}>
          {copyState === 'done' ? <Check /> : <Copy />}
          {copyState === 'done' ? 'Copied' : 'Copy request for IT'}
        </button>
        <small role="status">
          {copyState === 'done'
            ? 'Copied to your clipboard. Nothing was sent.'
            : 'Excludes IDs, account names and event data.'}
        </small>
      </div>
      {copyState === 'manual' && (
        <label>
          Select the text and press Ctrl+C
          <textarea rows={6} readOnly value={note} onFocus={(e) => e.currentTarget.select()} />
        </label>
      )}
    </section>
  )
}

// A single denial can affect hundreds of collection windows.
export function AccessHelp({ issues }: { issues: string[] }) {
  const byCause = new Map<string, Guide>()
  for (const issue of issues) {
    const guide = guideFor(issue)
    if (guide) byCause.set(guide.key, guide)
  }
  return (
    <>
      {Array.from(byCause.values()).map((guide) => (
        <Guidance key={guide.key} guide={guide} />
      ))}
    </>
  )
}

export function CaseConnection({ book, connected }: { book: Book; connected: boolean }) {
  if (!connected) {
    const method = book.CaseMethod === 'browser' ? 'Default browser' : 'Windows sign-in'
    return (
      <p>
        To update or compare this case, open Investigations and reconnect
        {book.CaseMethod ? (
          <>
            {' '}
            using <strong>{method}</strong>
          </>
        ) : null}{' '}
        with the original work account and registration. You can review saved events offline.
      </p>
    )
  }
  if (!book.LiveIssue) return null
  return guideFor(book.LiveIssue) ? (
    <AccessHelp issues={[book.LiveIssue]} />
  ) : (
    <p role="alert">Disconnect and reconnect to the original Microsoft directory for this case.</p>
  )
}

export function issueSummary(issue: string) {
  const guide = guideFor(issue)
  return guide
    ? (issue.startsWith('Not run · ') ? 'Not run · ' : '') + guide.reason.title + ' · ' + guide.code
    : issue
}

export function WorkAccess() {
  return (
    <details className="work-access">
      <summary>
        <ChevronDown />
        Check work account access
      </summary>
      <p>
        Use your regular work browser. These five checks are read-only. If you cannot see a setting, mark it
        unknown.
      </p>
      <ol>
        <li>
          <b>Defender.</b> Open Hunting → Advanced hunting. Check a known device and one approved table for
          the last 24 hours. An empty result cannot verify coverage.
        </li>
        <li>
          <b>App setup.</b> If Readiness shows Built in, use New collection → Ask IT for access.
          Administrators can choose Set up my organization. If your installation asks for IDs, use
          the setup guide for your organization’s registration.
        </li>
        <li>
          <b>App approval.</b> Ask your administrator to verify the application ID, delegated
          ThreatHunting.Read.All consent and any user assignment under Enterprise applications.
        </li>
        <li>
          <b>History.</b> In Defender settings, look for Microsoft Sentinel → Workspaces. In Azure, open the
          approved Log Analytics workspace → Tables. Check analytics retention for each table. Workspace
          queries may incur charges.
        </li>
        <li>
          <b>Windows.</b> Check your software policy for the desktop app and Timeline.SignIn.exe. Ask endpoint
          support if approval is unclear.
        </li>
      </ol>
      <p>
        For a first test, leave Graph alert details off. Use New collection → Last 24 hours → Check sources.
        Sign-in alone cannot confirm table access.
      </p>
    </details>
  )
}
