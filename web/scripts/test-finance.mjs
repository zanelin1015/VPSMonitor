import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import ts from 'typescript'

const sourcePath = new URL('../src/lib/currency.ts', import.meta.url)
const source = await readFile(sourcePath, 'utf8')
const transpiled = ts.transpileModule(source, {
  compilerOptions: {
    target: ts.ScriptTarget.ES2022,
    module: ts.ModuleKind.ES2022,
    importsNotUsedAsValues: ts.ImportsNotUsedAsValues.Remove,
    verbatimModuleSyntax: false,
  },
}).outputText

const dir = await mkdtemp(join(tmpdir(), 'vpsmonitor-finance-'))
try {
  await writeFile(join(dir, 'currency.mjs'), transpiled, 'utf8')
  const { summarizeMonthlyFinance, currentFinanceMonth, formatMoney, scopeAreaManagersToAgents } = await import(`file://${join(dir, 'currency.mjs')}`)
  const exchangeRates = { base: 'USD', date: '2026-06-18', rates: { USD: 1, CNY: 7, EUR: 0.9 }, loading: false, error: '' }
  const agent = {
    agent_id: 'a', agent_name: 'Offline VPS', tags: ['hk'], summary: {},
    renewal: { cost_amount: 120, cost_currency: 'CNY', cost_cycle: 'year', auto_renew: false },
    finance_clients: [{ client_id: 'alice', inbound_id: 1, inbound_tag: 'node-a', email: 'alice', enabled: false, node_enabled: false }],
  }
  const monthly = period(1, '2026-01-17', '2026-02-17', 310)
  const quarter = period(2, '2026-01-17', '2026-04-17', 900, 'quarter')
  const renewal = period(3, '2026-02-17', '2026-03-17', 280)
  const summarize = (month, periods, currency = 'CNY', rates = exchangeRates, managers = []) =>
    summarizeMonthlyFinance([agent], periods, currency, rates, managers, month)

  for (const timezone of ['UTC', 'Asia/Shanghai', 'America/New_York']) {
    process.env.TZ = timezone
    assert.equal(currentFinanceMonth(timestamp('2026-02-01')), '2026-02')
    assert.deepEqual(['01', '02', '03'].map(m => summarize(`2026-${m}`, [monthly]).revenueTotal), [150, 160, 0],
      'a closed client keeps the income accrued before its February 17 cutoff')
    assert.deepEqual(['01', '02', '03', '04', '05'].map(m => summarize(`2026-${m}`, [quarter]).revenueTotal), [150, 280, 310, 160, 0],
      'the quarter is allocated across exactly the four calendar months it overlaps')
    const both = summarize('2026-02', [monthly, renewal])
    assert.deepEqual(both.revenueRows.map(row => [row.key, row.monthlyAmount, row.calculation.serviceDays]), [
      ['period:1:0', 160, 16], ['period:3:0', 120, 12],
    ], 'a renewal at midnight neither overlaps the old term nor drops its last day')
    assert.equal(both.costTotal, 10, 'an offline VPS still bears its fixed monthly cost')
    assert.equal(both.profitTotal, 270)
  }

  const halfDay = period(4, '2026-02-01', '2026-02-01T12:00:00', 3)
  const partial = summarize('2026-02', [halfDay]).revenueRows[0]
  assert.equal(partial.calculation.periodDays, 0.5)
  assert.equal(partial.monthlyAmount, 3, 'a precise cutoff preserves the fractions of a service day')
  const small = period(5, '2026-01-30', '2026-04-01', 0.01, 'quarter')
  assert.equal(['01', '02', '03'].reduce((total, m) => total + summarize(`2026-${m}`, [small]).revenueTotal, 0), 0.01,
    'rounded monthly allocations always add back to the original charge')

  const usd = summarize('2026-01', [monthly], 'USD')
  assert.equal(usd.revenueRows[0].calculation.rate, 1 / 7)
  assert.equal(usd.revenueTotal, 21.43, 'the amount displayed in details reconciles to the total')
  assert.equal(usd.costTotal, 1.43)
  assert.equal(usd.profitTotal, 20)
  const missing = summarize('2026-01', [monthly], 'CAD')
  assert.equal(missing.missingRateCount, 2)
  assert.equal(missing.revenueRows[0].monthlyAmount, null)

  const managers = [areaManager(7, 'a'), areaManager(8, 'outside')]
  assert.deepEqual(scopeAreaManagersToAgents(managers, [agent], true).map(manager => manager.id), [7])
  assert.equal(scopeAreaManagersToAgents(managers, [agent], false).length, 2)
  const coveredByArea = { ...monthly, charges: [] }
  const withArea = summarize('2026-01', [coveredByArea], 'CNY', exchangeRates, [managers[0]])
  assert.equal(withArea.revenueTotal, 30, 'a covered client is not added to the area account charge')
  assert.equal(withArea.revenueRows[0].source, 'area_account')
  const pricedByCustomer = { ...monthly, charges: [{ amount: 620, currency: 'CNY', customer_id: 42, customer_name: 'Alice', override: true }] }
  const overrideRow = summarize('2026-01', [pricedByCustomer]).revenueRows[0]
  assert.equal(overrideRow.monthlyAmount, 300)
  assert.equal(overrideRow.source, 'customer_override')
  assert.equal(overrideRow.customerID, 42)
  assert.match(formatMoney(1410.62, 'USD'), /1[,.]?410[.,]62/, 'financial totals preserve two decimals')

  console.log('finance tests passed')
} finally {
  await rm(dir, { recursive: true, force: true })
}

function timestamp(value) {
  return Date.parse(`${value}${value.includes('T') ? '' : 'T00:00:00'}+08:00`)
}

function period(id, start, end, amount, cycle = 'month') {
  return { id, agent_id: 'a', agent_name: 'Offline VPS', client_id: 'alice', inbound_id: 1,
    inbound_tag: 'node-a', email: 'alice', start_time: timestamp(start), end_time: timestamp(end), cycle,
    charges: [{ amount, currency: 'CNY' }] }
}

function areaManager(id, agent_id) {
  return { id, username: `area-${id}`, enabled: true, billing_enabled: true, revenue_amount: 90,
    revenue_currency: 'CNY', revenue_cycle: 'quarter', agent_ids: [agent_id], created_at: '', updated_at: '' }
}
