import test from 'node:test'
import assert from 'node:assert/strict'
import {
  accessRequest,
  approvalReason,
  handoff,
  neededScopes,
  parseHandoff,
  publisherRequest,
  redirectURI,
  registrationIssue,
} from '../src/entra.ts'

const tenant = 'bbbb2222-2222-2222-2222-222222222222'
const client = 'aaaa1111-1111-1111-1111-111111111111'
const graph = '00000003-0000-0000-c000-000000000000'
test('the shared app requests consent without requiring either ID or another registration', () => {
  const basic = publisherRequest(false)
  assert.match(basic, /shared Timeline Downloader enterprise application/)
  assert.match(basic, /ThreatHunting\.Read\.All/)
  assert.match(basic, /New collection → Set up my organization/)
  assert.doesNotMatch(basic, /adminconsent\?|localhost/i)
  assert.doesNotMatch(
    basic,
    /SecurityIncident|SecurityAlert|tenant ID|Application \(client\) ID|register a new|redirect URI|[0-9a-f]{8}-[0-9a-f]{4}/i,
  )
  assert.match(publisherRequest(true), /SecurityAlert\.Read\.All, SecurityIncident\.Read\.All/)
})
test('only consent and missing-app diagnostics route to the organization guide', () => {
  for (const code of ['AADSTS65001', 'AADSTS90094', 'AADSTS65004', 'AADSTS700016']) {
    assert.ok(approvalReason(code))
  }
  for (const code of [
    'AADSTS53003',
    'AADSTS50105',
    'AADSTS50076',
    'HTTP 403',
    'Sign-in incomplete',
    'AADSTS65001: extra',
  ]) {
    assert.equal(approvalReason(code), '')
  }
})
const pair = 'Directory (tenant) ID = ' + tenant + '\nApplication (client) ID = ' + client

test('PowerShell and desktop IDs round-trip without changing permissions', () => {
  assert.equal(handoff(tenant, client.toUpperCase()), pair)
  assert.deepEqual(parseHandoff(pair.replace('\n', '\r\n') + '\r\n'), { tenant, client })
  assert.deepEqual(parseHandoff(pair.replaceAll(' = ', ': ')), { tenant, client })
  assert.deepEqual(parseHandoff(handoff('organizations', client)), { tenant: 'organizations', client })
})

test('invalid pairs, the Graph resource ID and a placeholder cannot start sign-in', () => {
  for (const [directory, app] of [
    ['', client],
    [tenant, tenant.toUpperCase()],
    [tenant, graph],
    ['wrong', client],
    [tenant, ''],
    [tenant, '00000000-0000-0000-0000-000000000000'],
  ]) {
    assert.ok(registrationIssue(directory, app))
    assert.equal(handoff(directory, app), '')
  }
})

test('clipboard input must be exactly the two labeled lines', () => {
  for (const input of [
    pair + '\nother = extra',
    pair.replace('Application (client) ID', 'Object ID'),
    pair.replace(tenant, client),
    pair.replace(client, graph),
    pair.replace(client, 'invalid'),
    pair.split('\n').reverse().join('\n'),
    pair.split('\n')[0],
    pair.repeat(2),
    'x'.repeat(300),
  ])
    assert.equal(parseHandoff(input), undefined)
})

test('redirect is derived only from a client ID or the registered browser loopback', () => {
  assert.equal(redirectURI(true, client), 'ms-appx-web://Microsoft.AAD.BrokerPlugin/' + client)
  assert.equal(redirectURI(false, ''), 'http://localhost')
  assert.equal(redirectURI(true, 'https://example.invalid'), '')
  assert.equal(redirectURI(true, graph), '')
})

test('support requests are scoped to the selected method and permissions', () => {
  assert.deepEqual(neededScopes(false), ['ThreatHunting.Read.All'])
  const basic = accessRequest(true, false)
  assert.match(basic, /Microsoft\.AAD\.BrokerPlugin\/\{client_id\}/)
  assert.match(basic, /ThreatHunting\.Read\.All/)
  assert.doesNotMatch(basic, /SecurityIncident|SecurityAlert|localhost/)
  const detailed = accessRequest(false, true)
  assert.match(detailed, /http:\/\/localhost/)
  assert.match(detailed, /ThreatHunting\.Read\.All, SecurityAlert\.Read\.All, SecurityIncident\.Read\.All/)
  assert.doesNotMatch(detailed, /BrokerPlugin/)
  assert.ok(!basic.includes(tenant) && !detailed.includes(client))
})
