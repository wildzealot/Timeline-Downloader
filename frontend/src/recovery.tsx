import { useCallback, useEffect, useRef, useState } from 'react'
import { Clock3, FolderOpen, Pause, Play } from 'lucide-react'
import { api, type Report, message, num } from './api'

export type StreamStatus = {
  ID: string
  Folder: string
  Active: boolean
  Reading: boolean
  Files: number
  Rows: number
  Updated: number
  Message: string
}

export function StreamPanel({ open }: { open: (name: string) => void }) {
  const [status, setStatus] = useState<StreamStatus>()
  const [error, issue] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (!api.StreamStatus) return
    let active = true
    const reload = () =>
      api
        .StreamStatus()
        .then((s) => {
          if (active) setStatus(s)
        })
        .catch((e) => {
          if (active) issue(message(e))
        })
    void reload()
    const timer = window.setInterval(reload, 5000)
    return () => {
      active = false
      window.clearInterval(timer)
    }
  }, [])
  async function toggle() {
    issue('')
    setBusy(true)
    try {
      if (status?.Active) await api.StopStream()
      else await api.WatchStream()
      setStatus(await api.StreamStatus())
    } catch (e) {
      issue(message(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="daily-panel" aria-label="Defender stream folder">
      <h2>
        <FolderOpen />
        Defender stream folder
      </h2>
      <p>
        Optional · Use a dedicated local folder already receiving Defender JSON from Azure Storage or Event
        Hubs for one organization. The app checks subfolders every minute while open and saves a separate
        encrypted snapshot. It does not connect to Azure or fill Graph gaps.
      </p>
      {error && (
        <p className="bad" role="alert">
          {error}
        </p>
      )}
      {status?.Folder && (
        <div className="daily-card recovery-card" role="status">
          <strong>{status.Folder}</strong>
          <p>{status.Reading ? 'Reading files…' : status.Message}</p>
          {status.Updated > 0 && (
            <small>
              {num(status.Files)} files · {num(status.Rows)} events ·{' '}
              {new Date(status.Updated).toLocaleString()}
            </small>
          )}
        </div>
      )}
      <div className="actions">
        <button disabled={busy} onClick={toggle}>
          {status?.Active ? 'Stop monitoring' : 'Choose stream folder'}
        </button>
        {status && status.Updated > 0 && (
          <button onClick={() => open(status.ID + '.tdcase')}>Open stream case</button>
        )}
      </div>
    </section>
  )
}

export type Recovery = {
  Tables?: { Name: string; Rows: number; Windows: number; Gaps: number }[]
  ID: string
  Name: string
  State: 'Waiting' | 'Collecting' | 'Paused' | 'Reconnect' | 'Ready' | 'Review'
  Message: string
  Due: number
  HuntingAt: number
  ArchiveAt: number
  DetailsAt: number
  Updated: number
  Rows: number
  Windows: number
  Gaps: number
  SourceMatches?: number
  CollectionPasses?: number
  FinalPasses?: number
  Recovered?: number
  Processed?: number
  Planned?: number
  Step?: string
  Limited?: boolean
  UpdateAvailable?: boolean
}

export function useRecoveries(report: Report | undefined, account: string, notify: (s: string) => void) {
  const [items, setItems] = useState<Recovery[]>([])
  const [unavailable, setUnavailable] = useState(false)
  const [missing, setMissing] = useState('')
  const previous = useRef<Record<string, string>>({})
  const [revision, setRevision] = useState(0)
  const reload = useCallback(() => setRevision((v) => v + 1), [])
  useEffect(() => {
    let active = true
    let tick: number
    async function refresh() {
      if (!api.Recoveries) return
      try {
        const next = (await api.Recoveries()) || []
        if (!active) return
        setUnavailable(false)
        setMissing(
          report?.RecoveryID && !next.some((j) => j.ID === report.RecoveryID) ? report.RecoveryID : '',
        )
        for (const j of next) {
          if (previous.current[j.ID] === j.State) continue
          if (j.ID === report?.RecoveryID) continue
          if (j.State === 'Ready')
            notify('Collection recovered. Open the updated snapshot in Investigations.')
          if (j.State === 'Reconnect') notify('A saved collection needs your sign-in. Open Investigations.')
          if (j.State === 'Review') notify('A saved collection needs review in Investigations.')
        }
        previous.current = Object.fromEntries(next.map((j) => [j.ID, j.State]))
        setItems(next)
      } catch {
        if (active) setUnavailable(true)
      } finally {
        if (active) tick = window.setTimeout(refresh, report?.RecoveryID || account ? 3000 : 8000)
      }
    }
    void refresh()
    return () => {
      active = false
      window.clearTimeout(tick)
    }
  }, [report, account, notify, revision])
  return [items, reload, unavailable, missing] as const
}

export function RecoveryPanel({
  jobs,
  open,
  refresh,
}: {
  jobs: Recovery[]
  open: (name: string) => void
  refresh: () => void
}) {
  const [busy, setBusy] = useState(false)
  const [problem, issue] = useState('')
  if (!jobs.length) return null
  async function act(id: string, action: string) {
    issue('')
    setBusy(true)
    try {
      await api.RecoveryAction(id, action)
      refresh()
    } catch (e) {
      issue(message(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="daily-panel" aria-label="Collection recovery">
      <h2>
        <Clock3 />
        Recovery queue
      </h2>
      <p>
        Keep the app open and connected. The active timeline refreshes automatically after each recovery pass.
        Save your notes before switching cases.
      </p>
      {problem && (
        <p className="bad" role="alert">
          {problem}
        </p>
      )}
      {jobs.map((j) => {
        const done = j.State === 'Ready' || j.State === 'Review'
        return (
          <article key={j.ID} className="daily-card recovery-card">
            <div className="line">
              <strong>{j.Name}</strong>
              <b className={j.State === 'Review' || j.State === 'Reconnect' ? 'bad' : ''}>{j.State}</b>
            </div>
            <p>
              {num(j.Rows)} events saved · {num(j.Windows)} verified intervals
              {j.Gaps > 0 && ' · ' + num(j.Gaps) + ' gaps'}
              {!!j.CollectionPasses && ' · Collection pass ' + num(j.CollectionPasses)}
              {!!j.FinalPasses && ' · Final check pass ' + num(j.FinalPasses)}
            </p>
            <p>{j.Message}</p>
            {j.Step && (
              <p>
                {j.Step} {j.Planned ? ' · ' + j.Processed + ' of ' + j.Planned + ' processed' : ''}
              </p>
            )}
            {!!j.SourceMatches && (
              <small>Initial source checks found {num(j.SourceMatches)} matches. Counts can change.</small>
            )}
            {!!j.Tables?.length && (
              <details>
                <summary>Progress by table</summary>
                {j.Tables.map((t) => (
                  <small key={t.Name}>
                    <strong>{t.Name}</strong> · {t.Windows ? num(t.Rows) + ' saved' : 'Count unknown'}
                    {t.Gaps > 0 && ' · ' + num(t.Gaps) + ' incomplete'}
                  </small>
                ))}
              </details>
            )}
            {!done &&
              [
                ['Hunting', j.HuntingAt],
                ['Archive', j.ArchiveAt],
                ['Alert details', j.DetailsAt],
              ].map(
                ([label, value]) =>
                  Number(value) > 0 && (
                    <small key={label}>
                      {label} eligible {new Date(Number(value)).toLocaleString()} local time
                    </small>
                  ),
              )}
            <div className="actions">
              <button disabled={busy || j.State === 'Collecting'} onClick={() => open(j.ID + '.tdcase')}>
                <FolderOpen />
                {j.State === 'Ready' ? 'Open updated case' : 'Open snapshot'}
              </button>
              {!done &&
                (j.State === 'Paused' ? (
                  <button disabled={busy} onClick={() => act(j.ID, 'resume')}>
                    <Play />
                    Resume
                  </button>
                ) : (
                  <button disabled={busy} onClick={() => act(j.ID, 'pause')}>
                    <Pause />
                    Pause
                  </button>
                ))}
              {(done || j.State === 'Paused') && (
                <button disabled={busy} onClick={() => act(j.ID, 'dismiss')}>
                  Dismiss and keep case
                </button>
              )}
            </div>
          </article>
        )
      })}
    </section>
  )
}
