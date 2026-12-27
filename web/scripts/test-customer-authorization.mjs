import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import ts from 'typescript'

async function load(file, replace = value => value) {
  const source = await readFile(new URL(`../src/lib/${file}.ts`, import.meta.url), 'utf8')
  const compiled = replace(ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } }).outputText)
  return import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)
}
const { customerMatchesSearch } = await load('customerSearch')
const { authorizationLabel, selectableCustomerIDs, customerAuthorizationPayload, authorizeCustomersBatch } = await load('customerBatchAuthorization')
const draft = { agent_id: 'agent-a', inbound_id: 1, client_id: 'client-a', client_email: 'email-a', public_client_name: 'A - email-a' }
const assignment = { ...draft, id: 9, customer_id: 1, enabled: false }
const user = (id, assignments = []) => ({ id, username: `user-${id}`, display_name: `显示名称 ${id}`, enabled: true, assignments })
assert.equal(customerMatchesSearch(user(1), ' USER-1 '), true)
assert.equal(customerMatchesSearch(user(1), '显示名称'), true)
assert.equal(customerMatchesSearch(user(1), 'missing'), false)
const ttAccount = { ...user(1), username: 'TT' }
const attRouteAccount = user(2, [{ ...assignment, public_client_name: 'IEPL-广州入口-US-ATT' }])
const searchAccounts = [ttAccount, attRouteAccount]
assert.deepEqual(searchAccounts.filter(customer => customerMatchesSearch(customer, ' tt ')), [ttAccount], 'account search ignores matching linked nodes')
assert.deepEqual(searchAccounts.filter(customer => customerMatchesSearch(customer, ' tt ', 'assignment')), [attRouteAccount], 'linked nodes can be found by switching scope')
assert.equal(customerMatchesSearch(ttAccount, ' ', 'assignment'), true, 'clearing the query shows all accounts')
assert.deepEqual(customerAuthorizationPayload({ ...draft, revenue_amount: 100, traffic_multiplier: 2, price_mode: 'override' }), {
  ...draft, inbound_tag: '',
}, 'quick authorization sends only the target, never billing or override data')

const entrances = ['MOE-IX-HK', 'MOE-IX-HK', 'YT-CNIX-HK'].map((inbound_tag, i) => ({
  name: '广州入口', inbound_tag, inbound_id: 20001 + i, enabled: true,
}))
const customers = [
  { ...ttAccount, status: 'other', entries: entrances },
  { ...user(2), status: 'current' },
  { ...user(3), status: 'disabled' },
  { ...user(4), status: 'unresolved' },
  ...Array.from({ length: 52 }, (_, index) => ({ ...user(index + 5), status: 'available' })),
]
assert.equal(authorizationLabel(customers[0]), '已通过其他入口授权（3 条）')
assert.equal(authorizationLabel(customers[1]), '当前入口已授权')
assert.equal(authorizationLabel(customers[2]), '已授权（停用）')
assert.equal(authorizationLabel(customers[3]), '链路待确认')
assert.deepEqual(selectableCustomerIDs(customers.filter(c => customerMatchesSearch(c, 'TT'))), [], 'TT cannot be selected through search')
assert.deepEqual(selectableCustomerIDs(customers), customers.slice(4).map(c => c.id), 'only available accounts can be selected across pages')
const posted = []
const progress = []
const result = await authorizeCustomersBatch(customers, [...customers.map(c => c.id), 5, 6], async ids => {
  posted.push(ids)
  return ids.map(id => {
    const row = customers.find(c => c.id === id)
    if (id === 5) return { ...row, status: 'other', entries: entrances }
    if (id === 6) return { ...row, error: '临时失败' }
    if (id === 7) return { ...row, status: 'unresolved', error: '链路待确认' }
    return { ...row, created: true, status: 'current' }
  })
}, (done, total) => progress.push([done, total]))
assert.deepEqual(posted.map(batch => batch.length), [50, 2], 'topology is resolved once per bounded batch')
assert.deepEqual(posted.flat(), selectableCustomerIDs(customers), 'dedupe selection and skip locked rows')
assert.deepEqual(progress, [[54, 56], [56, 56]])
assert.equal(result.created, 49)
assert.equal(result.skipped, 5, 'a new grant discovered on submit must be skipped')
assert.equal(result.failed.length, 2)
assert.deepEqual(result.retryIDs, [6], 'a broken link must not be selected for retry')
const retry = await authorizeCustomersBatch(result.customers, [1, 5, 6, 7, 8], async ids => {
  assert.deepEqual(ids, [6])
  return [{ ...user(6), created: true, status: 'current' }]
})
assert.equal(retry.created, 1)
assert.equal(retry.skipped, 4)
const failed = await authorizeCustomersBatch(customers, [5, 6], async () => { throw new Error('请求超时') })
assert.deepEqual(failed.retryIDs, [5, 6])
assert.equal(failed.failed[0].error, '请求超时')

const { createAppNavigationHandlers } = await load('appNavigation', code => code.replace(/import \{ nodeElementId, outboundElementId, ruleElementId \} from '.\/appHelpersAgent';/, 'const nodeElementId = () => ""; const outboundElementId = () => ""; const ruleElementId = () => "";'))
const changes = []
const setters = new Proxy({}, { get: (_, name) => (...args) => changes.push([name, ...args]) })
createAppNavigationHandlers(setters).openCustomerAuthorization(draft)
assert.deepEqual(changes, [['setCustomerAuthorizationDraft', draft]], 'authorization only opens modal, with no route/tab/search changes')
console.log('customer batch search, identity, dedupe, partial failure/retry, pricing and no-navigation tests passed')
