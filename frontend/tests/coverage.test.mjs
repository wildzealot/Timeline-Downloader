import test from 'node:test'
import assert from 'node:assert/strict'
import {
  countIssue,
  graphThrottled,
  categoryPending,
  importedRange,
  matchingSource,
  missingCategory,
  onlyCategory,
  scopeAdvice,
} from '../src/coverage.ts'

test('a limited final query marks only its affected category pending until counts match', () => {
  const report = {
    Mode: 'Microsoft Graph',
    Sources: [{ Name: 'DeviceNetworkEvents', Rows: 0 }],
    GraphRecovery: [{ State: 'Waiting' }],
    RecoveryID: 'local',
    Comparison: {
      Automatic: true,
      State: 'Recovering',
      Intervals: [{ Table: 'DeviceNetworkEvents', Issue: 'HTTP 429', Saved: 0, Service: 0 }],
    },
  }
  assert.equal(countIssue(report), true)
  assert.equal(graphThrottled(report), true)
  assert.equal(categoryPending(report, 'Network'), true)
  assert.equal(categoryPending(report, 'File'), false)
  assert.match(missingCategory(report, 'Network'), /retrying the final count/)
  const complete = {
    ...report,
    GraphRecovery: [{ State: 'Verified' }],
    Comparison: {
      Automatic: true,
      State: 'Complete',
      Intervals: [{ Table: 'DeviceNetworkEvents', Saved: 0, Service: 0 }],
    },
  }
  assert.equal(graphThrottled(complete), false)
  assert.equal(countIssue(complete), false)
  assert.equal(countIssue({ ...complete, Recheck: { Different: 1 } }), true)
  assert.equal(
    countIssue({ ...report, Comparison: { State: 'Incomplete — Attention Required', Intervals: [] } }),
    true,
  )
  assert.equal(countIssue({}), false)
})

test('unfinished sources do not look like a verified zero', () => {
  const r = {
    RecoveryID: 'local',
    CategoryCounts: { Process: 4 },
    Sources: ['DeviceProcessEvents', 'DeviceNetworkEvents', 'DeviceFileEvents'].map((Name) => ({
      Name,
      Issue: 'Retry after service hold',
      Retryable: true,
    })),
  }
  assert.equal(categoryPending(r, 'Network'), true)
  assert.equal(categoryPending(r, 'File'), true)
  assert.equal(categoryPending(r, 'Process'), false)
  assert.equal(categoryPending(r, 'Alert'), false)
  assert.equal(categoryPending({ ...r, RecoveryID: undefined }, 'Network'), false)
  assert.equal(categoryPending({ ...r, Sources: [] }, 'Network'), false)
})

test('queued tables and stream folders have distinct gap guidance', () => {
  const report = {
    Mode: 'Microsoft Graph',
    RecoveryID: 'job',
    Sources: [{ Name: 'DeviceFileEvents', Provider: 'Graph hunting', Issue: 'HTTP 429' }],
  }
  assert.match(missingCategory(report, 'File'), /recovery queue/)
  assert.match(missingCategory({ Mode: 'Defender stream' }, 'Network'), /folder/)
})

test('existing Graph cases explain provider throttling instead of implying absent activity', () => {
  const report = {
    Mode: 'Microsoft Graph',
    Sources: [
      { Provider: 'Graph hunting', Name: 'DeviceProcessEvents', Rows: 5 },
      {
        Provider: 'Graph hunting',
        Name: 'DeviceNetworkEvents',
        Rows: 0,
        Issue: 'Microsoft Graph is still throttling requests after retries. Try again later',
      },
      {
        Provider: 'Graph hunting',
        Name: 'DeviceFileEvents',
        Rows: 0,
        Issue: 'Not run · Microsoft Graph is still throttling requests after retries. Try again later',
      },
    ],
  }
  assert.equal(graphThrottled(report), true)
  assert.match(missingCategory(report, 'Network'), /rate limit/)
  assert.match(missingCategory(report, 'File'), /retry missing intervals/)
  assert.equal(graphThrottled({ Sources: [{ Provider: 'Graph hunting', Issue: 'HTTP 403' }] }), false)
})

test('whole-case warnings use committed counts and distinguish an empty case', () => {
  const files = { Mode: 'Imported files', Rows: 5, CategoryCounts: { Process: 5 } }
  assert.equal(onlyCategory(files), 'Process')
  assert.equal(onlyCategory({ Rows: 0, CategoryCounts: null }), undefined)
  assert.equal(onlyCategory({ ...files, CategoryCounts: { Process: 4, Network: 1 } }), undefined)
  assert.match(scopeAdvice(files), /Entire timeline/)
  assert.match(missingCategory({ ...files, Skipped: 2 }, 'File'), /DeviceFileEvents.*skipped/)
  assert.match(missingCategory(files, 'Network'), /DeviceNetworkEvents/)
})

test('table checks distinguish exclusions, failures, paused windows and true zero counts', () => {
  const report = { Mode: 'Microsoft Graph', Sources: [] }
  assert.match(missingCategory(report, 'Alert'), /Include alert evidence/)
  assert.match(missingCategory(report, 'Network'), /No DeviceNetworkEvents source/)
  assert.match(missingCategory({ ...report, Paused: true }, 'Network'), /paused/)
  report.Sources.push({ Name: 'DeviceNetworkEvents', Rows: 0 })
  assert.match(missingCategory(report, 'Network'), /returned no rows/)
  report.Sources.push({ Name: 'DeviceNetworkEvents', Rows: 0, Issue: 'Access denied' })
  assert.match(missingCategory(report, 'Network'), /failed/)
})

test('only successful, nonempty sources count across all checked windows', () => {
  const Checks = [
    { Table: 'DeviceNetworkEvents', Rows: 0 },
    { Table: 'DeviceFileEvents', Rows: 1, Issue: 'failed' },
  ]
  assert.equal(matchingSource({ Checks }), undefined)
  Checks.push({ Table: 'DeviceProcessEvents', Rows: 3 }, { Table: 'DeviceProcessEvents', Rows: 6 })
  assert.equal(matchingSource({ Checks }), 'DeviceProcessEvents')
  Checks.push({ Table: 'DeviceNetworkEvents', Rows: 1 })
  assert.equal(matchingSource({ Checks }), undefined)
})

test('prefill covers observed UTC minutes and never substitutes dates or requests the future', () => {
  const now = Date.parse('2026-04-05T15:03:43.907Z')
  const Start = Date.parse('2026-04-05T08:01:34.123Z')
  const End = Date.parse('2026-04-05T11:59:59.999Z')
  assert.deepEqual(importedRange({ Start, End }, now), {
    from: '2026-04-05T08:01',
    to: '2026-04-05T12:00:00.000',
  })
  assert.equal(importedRange({ Start, End: now - 1 }, now).to, '2026-04-05T15:03:43.907')
  assert.deepEqual(importedRange({ Start, End: now + 1 }, now), { from: '', to: '' })
  assert.deepEqual(importedRange({ Start: 0, End: 0 }, now), { from: '', to: '' })
})
