import { useEffect, useState } from 'react'
import { CalendarClock, FolderOpen, RefreshCw, PauseCircle, CalendarPlus } from 'lucide-react'
import { AccessHelp, issueSummary } from './access'
import { api, type Book, type DailyStatus, type Report, message, utc, num } from './api'
import { countIssue } from './coverage'

type Props = {
  report: Report
  book: Book
  connected: string
  details: boolean
  open: (id: string) => void
  foreground: boolean
  action: (start: boolean, run: () => Promise<unknown>) => void
  changes: (items: DailyStatus[]) => void
}
function stamp(t: number) {
  return utc(new Date(t).toISOString()).slice(0, 16) + ' UTC'
}

export function Schedules({ report, book, connected, details, open, foreground, action, changes }: Props) {
  const [items, setItems] = useState<DailyStatus[]>([])
  const [plan, setPlan] = useState(false)
  const [remove, setRemove] = useState('')
  const [name, label] = useState(book.Name.slice(0, 70))
  const [at, time] = useState('08:00')
  const [problem, issue] = useState('')
  const [version, reload] = useState(0)
  useEffect(() => {
    let active = true
    const refresh = () =>
      api
        .Schedules()
        .then((items) => {
          if (active) {
            setItems(items)
            changes(items)
            issue('')
          }
        })
        .catch((e) => {
          if (active) issue(message(e))
        })
    void refresh()
    const timer = setInterval(() => {
      if (!document.hidden) void refresh()
    }, 30000)
    return () => {
      active = false
      clearInterval(timer)
    }
  }, [version, connected, changes])
  const reason = !book.CanResume
    ? 'Collect or reopen a live Windows case to schedule new activity.'
    : book.CaseMethod === 'browser'
      ? 'Browser cases can update while open. To schedule updates after closing the app, start a new case with Windows sign-in.'
      : !connected
        ? 'Connect with the original Windows work account.'
        : !book.Schedulable
          ? 'Use Windows sign-in and a case collected by this account in version 0.6 or later.'
          : book.Details && !details
            ? 'Reconnect with Graph alert details enabled.'
            : report.Issues || report.Paused || countIssue(report)
              ? 'Finish the collection and resolve missing intervals first.'
              : Date.now() - report.End > 28 * 86400000
                ? 'Collect new activity to bring the case up to date.'
                : foreground
                  ? 'Turn off daily updates while open before creating a Windows schedule.'
                  : ''
  return (
    <section className="daily-panel" aria-label="Daily schedules">
      <div className="line">
        <h2>
          <CalendarClock />
          Daily schedules
        </h2>
        <button
          className="icon"
          title="Refresh schedules"
          aria-label="Refresh schedules"
          onClick={() => reload((x) => x + 1)}
        >
          <RefreshCw />
        </button>
      </div>
      <p>
        Windows can update an encrypted copy after you close the app. Stay signed in to Windows. Disconnecting
        here pauses schedules for that Microsoft account. New schedules check every 15 minutes for unfinished
        work. The next daily collection still starts at your selected time.
      </p>
      {problem && (
        <p className="bad" role="alert">
          {problem}
        </p>
      )}
      {items.map((item) => (
        <article className="daily-card" key={item.ID}>
          <div className="line">
            <strong>{item.Name}</strong>
            <b className={item.State === 'Scheduled' ? '' : 'bad'}>{item.State}</b>
          </div>
          {item.At && (
            <p>
              Daily at {item.At} local time · Updated through {stamp(item.Through)}
            </p>
          )}
          {item.Last > 0 && (
            <small>
              Last attempt {stamp(item.Last)}
              {item.State === 'Scheduled' ? ' · ' + num(item.Added) + ' events added' : ''}
            </small>
          )}
          {item.RetryAt > 0 && (
            <p>
              Next eligible retry {stamp(item.RetryAt)} · {num(item.PendingRows)} events saved separately
            </p>
          )}
          {item.DetailsAt > 0 && <p>Alert details can resume from {stamp(item.DetailsAt)}.</p>}
          {item.State === 'Scheduled' && item.Last > 0 && (
            <p>
              {num(item.NewFindings)} new {item.NewFindings === 1 ? 'finding' : 'findings'} in the last
              update. Open the latest case and select Threat Hunting to review.
            </p>
          )}
          {item.Message && (
            <>
              <p className="bad">{issueSummary(item.Message)}</p>
              <AccessHelp issues={[item.Message]} />
            </>
          )}
          {(item.State === 'Paused' || item.State === 'Review') && (
            <p>
              Open the saved case, resolve the issue and stop this schedule before creating a replacement.
            </p>
          )}
          <small>Windows task · Timeline Downloader {item.ID}</small>
          <div className="actions">
            {remove === item.ID ? (
              <>
                <span>Stop updates and keep the saved case?</span>
                <button onClick={() => setRemove('')}>Cancel</button>
                <button onClick={() => action(false, () => api.StopDaily(item.ID))}>
                  Stop and keep case
                </button>
              </>
            ) : (
              <>
                <button onClick={() => open(item.ID + '.tdcase')}>
                  <FolderOpen />
                  Open latest
                </button>
                <button onClick={() => setRemove(item.ID)}>
                  <PauseCircle />
                  Stop schedule
                </button>
              </>
            )}
          </div>
        </article>
      ))}
      {reason ? (
        <p className="quiet">{reason}</p>
      ) : !plan ? (
        <button onClick={() => setPlan(true)}>
          <CalendarPlus />
          Schedule this case
        </button>
      ) : (
        <form
          className="daily-card"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim()) action(true, () => api.StartDaily(name.trim(), at))
          }}
        >
          <label>
            Schedule name
            <input
              required
              value={name}
              maxLength={70}
              placeholder="e.g. Endpoint review"
              onChange={(e) => label(e.target.value)}
            />
          </label>
          <label>
            Daily time on this PC
            <input type="time" required value={at} onChange={(e) => time(e.target.value)} />
          </label>
          <p>
            <strong>{connected}</strong>
            <br />
            {report.Scope}
          </p>
          <p>
            Creates a visible task in Windows Task Scheduler for this profile. The app checks that Windows can
            sign in silently as the same analyst. It queries new Graph activity only and leaves 30 minutes for
            ingestion. Very late events may be missed.
          </p>
          <p>
            Each successful update checks for new findings. Choose notification categories in Threat Hunting
            before scheduling. Later edits to your open investigation stay separate. Stop the schedule before
            moving the executable or upgrading the installation.
          </p>
          <div className="actions">
            <button type="button" onClick={() => setPlan(false)}>
              Cancel
            </button>
            <button className="primary" disabled={!name.trim() || !at}>
              Create Windows schedule
            </button>
          </div>
        </form>
      )}
    </section>
  )
}
