import { useEffect, useState } from 'react'
import { CheckCircle2, AlertCircle, Clock3, LoaderCircle, PauseCircle } from 'lucide-react'
import { num } from './api'
import type { Recovery } from './recovery'
import './transfer.css'

type Props = {
  job?: Recovery
  background?: boolean
  updating: boolean
  problem: string
  investigate?: () => void
  limited: boolean
  reconnect?: () => void
}

function RetryTime({ due }: { due: number }) {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(timer)
  }, [])
  const seconds = Math.ceil((due - now) / 1000)
  if (seconds <= 0) return <span>Eligible now · waiting for the next automatic check</span>
  const when = new Date(due)
  const time = when.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit', second: '2-digit' })
  const day = when.toDateString() === new Date(now).toDateString() ? '' : when.toLocaleDateString() + ' '
  const delay =
    (seconds >= 3600 ? Math.floor(seconds / 3600) + 'h ' : '') +
    Math.floor((seconds % 3600) / 60) +
    'm ' +
    (seconds % 60) +
    's'
  return (
    <span>
      Next attempt from {day}
      {time} local <span aria-live="off">· {delay}</span>
    </span>
  )
}

// No service requests on a timer here. Deadlines and verified counts come
// from the local queue, and a delayed poll never implies a successful run.
export function Transfer({ job: j, background, updating, problem, investigate, limited, reconnect }: Props) {
  const waiting = j?.State === 'Waiting'
  const needsHelp = !!problem || j?.State === 'Reconnect' || j?.State === 'Review'
  const ready = j?.State === 'Ready'
  const paused = j?.State === 'Paused'
  const applying = !problem && (updating || j?.UpdateAvailable)
  const working = applying || j?.State === 'Collecting'
  const Icon = needsHelp
    ? AlertCircle
    : working
      ? LoaderCircle
      : ready
        ? CheckCircle2
        : paused
          ? PauseCircle
          : Clock3
  const title = problem
    ? 'Status needs attention'
    : applying
      ? 'Updating the timeline'
      : !j
        ? 'Checking recovery status'
        : waiting
          ? (j.Limited || limited) && j.HuntingAt === j.Due
            ? 'Microsoft Graph rate limit'
            : 'Automatic retry scheduled'
          : ready
            ? 'Recovery complete'
            : paused
              ? 'Recovery paused'
              : j.State === 'Reconnect'
                ? 'Sign-in needed'
                : j.State === 'Review'
                  ? 'Review needed'
                  : 'Collecting missing events'
  const info =
    problem ||
    (applying
      ? 'Applying verified updates and keeping your investigation notes.'
      : !j
        ? 'Your saved events are available.'
        : waiting
          ? j.FinalPasses && !j.Gaps && (j.HuntingAt || j.ArchiveAt)
            ? 'The final check will retry automatically. Keep the app open and connected.'
            : 'Keep the app open and connected. Retry is automatic.'
          : ready
            ? background
              ? 'Available in Investigations.'
              : j.FinalPasses
                ? 'Final counts matched. See Coverage for the full report.'
                : 'Timeline updated. All intervals checked.'
            : j.State === 'Collecting'
              ? j.Step || 'Checking saved progress.'
              : j.Message)
  return (
    <div className={'transfer' + (needsHelp || paused ? ' attention' : '')} role="status">
      <Icon className={working && !needsHelp ? 'spin' : ''} aria-hidden />
      <div>
        <div className="transfer-info">
          <strong>
            {background && 'Background · '}
            {title}
          </strong>
          {j && (
            <span>
              {num(j.Rows)} saved{j.SourceMatches ? ' · ' + num(j.SourceMatches) + ' initial matches' : ''}
              {!!j.CollectionPasses &&
                j.State !== 'Collecting' &&
                ' · Collection pass ' + num(j.CollectionPasses)}
              {!!j.FinalPasses && j.State !== 'Collecting' && ' · Final check pass ' + num(j.FinalPasses)}
              {!!j.Recovered && ' · ' + num(j.Recovered) + ' added'}
              {j.Gaps > 0 && j.State !== 'Collecting' ? ' · ' + num(j.Gaps) + ' incomplete intervals' : ''}
              {!!j.Planned &&
                j.State === 'Collecting' &&
                ' · ' + (j.Processed || 0) + ' of ' + j.Planned + ' processed'}
            </span>
          )}
        </div>
        <div className="transfer-info">
          {!problem && !applying && waiting && j.Due > 0 && <RetryTime due={j.Due} />}
          <span>{info}</span>
        </div>
      </div>
      {reconnect ? (
        <button onClick={reconnect}>Reconnect</button>
      ) : (
        investigate && <button onClick={investigate}>View recovery queue</button>
      )}
    </div>
  )
}
