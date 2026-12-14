import { useState } from 'react'
import { categories, clockISO, zone, date, eventsLabel, num, time, type Filter, type Page } from './api'
import { RotateCcw } from 'lucide-react'
import { categoryPending } from './coverage'
import type { Report } from './api'

type Props = { page: Page; report: Report; filter: Filter; update: (patch: Partial<Filter>) => void }
const clock = (n: number, step: number) =>
  step >= 60000 ? time(n) : clockISO(n).slice(11, step >= 1000 ? 19 : 23)
const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })

export function Chart({ page, report, filter, update }: Props) {
  const [hover, setHover] = useState<number | null>(null)
  const { Step: step, Start: start, End: end, Bins: bins } = page
  const total = categories.reduce((sum, k) => sum + (page.CategoryCounts[k] ?? 0), 0)
  const counts = bins.map((b) => Object.values(b).reduce((x, y) => x + y, 0))
  const first = counts.findIndex(Boolean)
  const highest = Math.max(1, ...counts)
  const units = Math.pow(10, Math.max(0, Math.floor(Math.log10(highest / 6))))
  const spacing = Math.ceil(
    ([1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].find((u) => u * units >= highest / 8) ?? 10) * units,
  )
  const ticks = Math.ceil(highest / spacing)
  const peak = ticks * spacing
  const long = end - start > 86400000
  const label = (n: number) =>
    long
      ? new Date(n).toLocaleDateString('en-US', {
          timeZone: zone() === 'UTC' ? 'UTC' : undefined,
          month: 'short',
          day: 'numeric',
        }) + (end - start < 604800000 ? ' ' + time(n) : '')
      : clock(n, step)
  return (
    <section className="panel chart" aria-label="Activity over time">
      <div className="line">
        <h2>Activity</h2>
        {!!(filter.From || filter.To) && (
          <button className="link" onClick={() => update({ From: 0, To: 0 })}>
            <RotateCcw />
            Reset time
          </button>
        )}
        <div className="legend" role="group" aria-label="Categories matching the other filters">
          {(['', ...categories] as const).map((k) => {
            const n = k ? (page.CategoryCounts[k] ?? 0) : total
            const pending = k && categoryPending(report, k)
            const label = (k || 'All categories') + ' · ' + (pending ? 'Collection pending' : eventsLabel(n))
            return (
              <button
                key={k}
                data-kind={k}
                aria-pressed={filter.Kind === k}
                aria-label={label}
                title={label + ' matching the other filters'}
                onClick={() => update({ Kind: filter.Kind === k ? '' : k })}
              >
                <span className="category-name">
                  {k && <i />}
                  {k || 'All'}
                </span>
                <span>{pending ? 'Pending' : n >= 10000 ? compact.format(n) : num(n)}</span>
              </button>
            )
          })}
        </div>
      </div>
      {counts.some(Boolean) && end - start === 1 ? (
        <div className="no-chart">
          {eventsLabel(counts[0])} · {date(start)} {clock(start, step)} {zone()}
        </div>
      ) : counts.some(Boolean) ? (
        <div className="plot">
          {Array.from({ length: ticks + 1 }, (_, i) => (
            <div key={i} className="gridline" style={{ bottom: (i * 100) / ticks + '%' }}>
              <span>{compact.format(i * spacing)}</span>
            </div>
          ))}
          <div className="bars" onMouseLeave={() => setHover(null)}>
            {bins.map((bin, i) => {
              const from = start + step * i,
                to = Math.min(end, from + step)
              return (
                <button
                  className="bin"
                  key={i}
                  aria-label={
                    date(from) + ' ' + clock(from, step) + ' ' + zone() + ', ' + eventsLabel(counts[i])
                  }
                  tabIndex={i === first ? 0 : -1}
                  onKeyDown={(e) => {
                    if (!['ArrowLeft', 'ArrowRight'].includes(e.key)) return
                    e.preventDefault()
                    const direction = e.key === 'ArrowLeft' ? -1 : 1
                    let j = i + direction
                    while (j >= 0 && j < bins.length && !counts[j]) j += direction
                    const target = e.currentTarget.parentElement?.children[j]
                    if (target instanceof HTMLButtonElement) target.focus()
                  }}
                  disabled={!counts[i] || to <= from || end - start <= 1}
                  onMouseEnter={() => setHover(i)}
                  onFocus={() => setHover(i)}
                  onBlur={() => setHover(null)}
                  onClick={() => {
                    setHover(null)
                    update({ From: from, To: to })
                  }}
                >
                  {categories.map((k) =>
                    bin[k] ? (
                      <span key={k} data-kind={k} style={{ height: ((bin[k] || 0) * 100) / peak + '%' }} />
                    ) : null,
                  )}
                </button>
              )
            })}
          </div>
          <div className="pins">
            {bins.map((bin, i) =>
              bin.Alert ? (
                <button
                  key={i}
                  className="pin"
                  aria-label={
                    'Show alert evidence at ' +
                    date(start + i * step) +
                    ' ' +
                    clock(start + i * step, step) +
                    ' ' +
                    zone()
                  }
                  title={bin.Alert + ' alert evidence records · Show in timeline'}
                  style={{ left: ((i + 0.5) / bins.length) * 100 + '%' }}
                  onClick={() => {
                    setHover(null)
                    update({
                      Kind: 'Alert',
                      From: start + step * i,
                      To: Math.min(end, start + step * (i + 1)),
                    })
                  }}
                />
              ) : null,
            )}
          </div>
          {Array.from({ length: 9 }, (_, i) => (
            <span
              key={i}
              className={'xlabel ' + (long || step < 60000 ? 'wide' : '')}
              style={{ left: i * 12.5 + '%' }}
            >
              {label(i === 8 ? end - 1 : start + Math.floor(((end - start) * i) / 8))}
              {long ? '' : ' ' + zone()}
            </span>
          ))}
          {hover !== null && bins[hover] && (
            <div
              className="tip"
              style={{ left: 'min(calc(100% - 17rem), ' + (hover * 100) / bins.length + '%)' }}
            >
              {date(start + hover * step)} · {clock(start + hover * step, step)} {zone()}
              <br />
              <b>{eventsLabel(counts[hover])}</b> · Click to zoom
            </div>
          )}
        </div>
      ) : (
        <div className="no-chart">No dated events in this view</div>
      )}
    </section>
  )
}
