import type { AgentListItem, AreaManagerAdminView, ClientServicePeriod, VPSRenewalConfig } from '../types'

export const COMMON_COST_CURRENCIES = ['USD', 'USDT', 'CNY', 'CAD', 'EUR', 'HKD', 'JPY', 'GBP', 'AUD', 'SGD']
export const DEFAULT_COST_CURRENCY = 'USD'
export const COST_CURRENCY_STORAGE_KEY = 'bridge-core.cost-currency'
export const REVENUE_CURRENCIES = ['CNY', 'USDT']

export type CurrencyCode = string

export interface ExchangeRatesState {
  base: CurrencyCode
  date: string
  rates: Record<CurrencyCode, number>
  loading: boolean
  error: string
}

export interface MonthlyFinanceSummary {
  available: boolean
  error?: string
  costTotal: number
  revenueTotal: number
  profitTotal: number
  costCount: number
  revenueCount: number
  missingRateCount: number
  costRows: MonthlyFinanceCostDetail[]
  revenueRows: MonthlyFinanceRevenueDetail[]
}

export interface MonthlyFinancePaymentInfo {
  date: string
  status: 'paid' | 'today' | 'pending'
}

export interface MonthlyFinanceCalculation {
  sourceMonthlyAmount: number
  rate: number | null
  cycleMonths?: number
  serviceDays?: number
  periodDays?: number
  roundingAdjustment?: boolean
}

export interface MonthlyFinanceCostDetail {
  key: string
  agentID: string
  agentName: string
  tags: string[]
  amount: number
  currency: CurrencyCode
  cycle: VPSRenewalConfig['cost_cycle']
  monthlyAmount: number | null
  payment: MonthlyFinancePaymentInfo | null
  calculation: MonthlyFinanceCalculation
}

export interface MonthlyFinanceRevenueDetail {
  key: string
  agentID: string
  agentName: string
  inboundID: number
  inboundTag: string
  nodeLabel: string
  clientLabel: string
  customerID?: number
  customerName?: string
  amount: number
  currency: CurrencyCode
  cycle: VPSRenewalConfig['cost_cycle']
  monthlyAmount: number | null
  startTime?: number
  endTime?: number
  priceAmount?: number
  priceCycle?: VPSRenewalConfig['cost_cycle']
  calculatedFrom?: number
  calculatedUntil?: number
  source: 'client' | 'customer_override' | 'customer_total' | 'area_account'
  calculation: MonthlyFinanceCalculation
}

const DAY_MS = 86_400_000
const BEIJING_OFFSET_MS = 8 * 3_600_000

export function currentFinanceMonth(now = Date.now()): string {
  return new Date(now + BEIJING_OFFSET_MS).toISOString().slice(0, 7)
}

function financeMonthBounds(month: string): [number, number] {
  const first = new Date(`${month}-01T00:00:00Z`)
  const start = first.getTime() - BEIJING_OFFSET_MS
  first.setUTCMonth(first.getUTCMonth() + 1)
  return [start, first.getTime() - BEIJING_OFFSET_MS]
}

function serviceMonthCents(cents: number, start: number, end: number, from: number, until: number): number {
  const duration = end - start
  let remaining = cents
  for (let cursor = start; cursor < from && remaining > 0;) {
    const next = financeMonthBounds(currentFinanceMonth(cursor))[1]
    remaining -= Math.min(remaining, Math.round(cents * (next - cursor) / duration))
    cursor = next
  }
  return until === end ? remaining : Math.min(remaining, Math.round(cents * (until - from) / duration))
}

export function summarizeMonthlyFinance(
  agents: AgentListItem[],
  periods: ClientServicePeriod[],
  targetCurrency: CurrencyCode,
  exchangeRates: ExchangeRatesState,
  areaManagers: AreaManagerAdminView[] = [],
  month = currentFinanceMonth(),
): MonthlyFinanceSummary {
  const costRows = buildMonthlyFinanceCostDetails(agents, targetCurrency, exchangeRates, month)
  const revenueRows = buildMonthlyFinanceRevenueDetails(agents, periods, targetCurrency, exchangeRates, areaManagers, month)
  const costs = costRows.filter(row => row.monthlyAmount !== null)
  const revenues = revenueRows.filter(row => row.monthlyAmount !== null)
  const cents = (rows: Array<{ monthlyAmount: number | null }>) => rows.reduce((total, row) => total + Math.round((row.monthlyAmount ?? 0) * 100), 0)
  const costCents = cents(costs)
  const revenueCents = cents(revenues)
  return {
    available: true,
    costRows,
    revenueRows,
    costTotal: costCents / 100,
    revenueTotal: revenueCents / 100,
    profitTotal: (revenueCents - costCents) / 100,
    costCount: costs.length,
    revenueCount: revenues.length,
    missingRateCount: costRows.length + revenueRows.length - costs.length - revenues.length,
  }
}

export function scopeAreaManagersToAgents(
  areaManagers: AreaManagerAdminView[],
  agents: AgentListItem[],
  restrictToAgentScope: boolean,
): AreaManagerAdminView[] {
  if (!restrictToAgentScope) {
    return areaManagers
  }
  const agentIDs = new Set(agents.map((agent) => agent.agent_id))
  return areaManagers.filter((manager) => {
    const assignments = manager.assignments || []
    if (assignments.length) {
      return assignments.some((assignment) => assignment.enabled && agentIDs.has(assignment.agent_id))
    }
    return (manager.agent_ids || []).some((agentID) => agentIDs.has(agentID))
  })
}

export function buildMonthlyFinanceCostDetails(
  agents: AgentListItem[], targetCurrency: CurrencyCode, exchangeRates: ExchangeRatesState, month = currentFinanceMonth(),
): MonthlyFinanceCostDetail[] {
  return agents.flatMap(agent => {
    const renewal = agent.renewal
    const amount = Number(renewal?.cost_amount || 0)
    const startDate = renewal?.start_date?.trim()
    if (amount <= 0 || (startDate && startDate.slice(0, 7) > month)) return []
    const currency = normalizeCurrencyCode(renewal?.cost_currency)
    const cycle = normalizeBillingCycleValue(renewal?.cost_cycle)
    const cycleMonths = billingCycleMonths(cycle)
    const calculation = financeCalculation(amount / cycleMonths, currency, targetCurrency, exchangeRates, { cycleMonths })
    return [{
      key: agent.agent_id,
      agentID: agent.agent_id,
      agentName: agent.agent_name || agent.summary?.hostname || agent.agent_id,
      tags: agent.tags || [],
      amount, currency, cycle, calculation,
      monthlyAmount: convertedFinanceAmount(calculation),
      payment: month === currentFinanceMonth() ? costPaymentInfo(startDate, cycle) : null,
    }]
  })
}

export function buildMonthlyFinanceRevenueDetails(
  agents: AgentListItem[], periods: ClientServicePeriod[], targetCurrency: CurrencyCode, exchangeRates: ExchangeRatesState,
  areaManagers: AreaManagerAdminView[] = [], month = currentFinanceMonth(),
): MonthlyFinanceRevenueDetail[] {
  const [monthStart, monthEnd] = financeMonthBounds(month)
  const agentsByID = new Map(agents.map(agent => [agent.agent_id, agent]))
  const rows = periods.flatMap(period => {
    const from = Math.max(monthStart, period.start_time)
    const until = Math.min(monthEnd, period.end_time)
    if (until <= from) return []
    const agent = agentsByID.get(period.agent_id)
    const node = agent?.finance_clients?.find(client => period.client_id && client.client_id
      ? period.client_id === client.client_id
      : period.inbound_id === client.inbound_id && period.email === client.email)
    const duration = period.end_time - period.start_time
    const covered = until - from
    return period.charges.map((charge, index): MonthlyFinanceRevenueDetail => {
      const cents = Math.round(charge.amount * 100)
      const allocated = serviceMonthCents(cents, period.start_time, period.end_time, from, until)
      const calculation = financeCalculation(allocated / 100, charge.currency, targetCurrency, exchangeRates, {
        serviceDays: covered / DAY_MS,
        periodDays: duration / DAY_MS,
        roundingAdjustment: allocated !== Math.round(cents * covered / duration),
      })
      return {
        key: `period:${period.id}:${index}`,
        agentID: period.agent_id,
        agentName: agent?.agent_name || period.agent_name || period.agent_id,
        inboundID: period.inbound_id,
        inboundTag: period.inbound_tag || '',
        nodeLabel: node?.inbound_remark || period.inbound_tag || '',
        clientLabel: node?.comment || period.email || period.client_id || '客户端',
        customerID: charge.customer_id,
        customerName: charge.customer_name,
        amount: charge.amount,
        currency: charge.currency,
        cycle: period.cycle,
        monthlyAmount: convertedFinanceAmount(calculation),
        startTime: period.start_time,
        endTime: period.end_time,
        priceAmount: charge.price_amount,
        priceCycle: charge.price_cycle,
        calculatedFrom: from,
        calculatedUntil: until,
        source: charge.source === 'customer_total' || period.source === 'customer_total'
          ? 'customer_total'
          : charge.override ? 'customer_override' : 'client',
        calculation,
      }
    })
  })
  for (const manager of areaManagers) {
    if (!manager.enabled || !manager.billing_enabled || Number(manager.revenue_amount || 0) <= 0) continue
    const createdAt = Date.parse(manager.created_at)
    if (Number.isFinite(createdAt) && currentFinanceMonth(createdAt) > month) continue
    const amount = Number(manager.revenue_amount)
    const currency = normalizeCurrencyCode(manager.revenue_currency || 'CNY')
    const cycle = normalizeBillingCycleValue(manager.revenue_cycle)
    const cycleMonths = billingCycleMonths(cycle)
    const calculation = financeCalculation(amount / cycleMonths, currency, targetCurrency, exchangeRates, { cycleMonths })
    const label = manager.display_name || manager.username
    rows.push({ key: `area:${manager.id}`, agentID: '', agentName: '区域账号', inboundID: 0, inboundTag: '',
      nodeLabel: '区域账号整体收费', clientLabel: label, customerName: label, amount, currency, cycle,
      monthlyAmount: convertedFinanceAmount(calculation), source: 'area_account', calculation })
  }
  return rows
}

function financeCalculation(
  sourceMonthlyAmount: number, currency: CurrencyCode, targetCurrency: CurrencyCode, exchangeRates: ExchangeRatesState,
  factors: Pick<MonthlyFinanceCalculation, 'cycleMonths' | 'serviceDays' | 'periodDays' | 'roundingAdjustment'>,
): MonthlyFinanceCalculation {
  return { sourceMonthlyAmount, rate: convertCurrency(1, normalizeCurrencyCode(currency), targetCurrency, exchangeRates), ...factors }
}

function convertedFinanceAmount(calculation: MonthlyFinanceCalculation): number | null {
  return calculation.rate === null ? null : Math.round(calculation.sourceMonthlyAmount * calculation.rate * 100) / 100
}

function costPaymentInfo(startDate: string | undefined, cycle: VPSRenewalConfig['cost_cycle']): MonthlyFinancePaymentInfo | null {
  const start = parseDateOnly(startDate)
  if (!start) {
    return null
  }
  return periodicPaymentInfo(start, cycle)
}

function periodicPaymentInfo(start: Date, cycle: VPSRenewalConfig['cost_cycle']): MonthlyFinancePaymentInfo {
  const today = todayDateOnly()
  const cycleMonths = billingCycleMonths(cycle || 'month')
  const startMonth = monthSerial(start)
  const currentMonth = monthSerial(today)
  let due: Date
  if (currentMonth < startMonth) {
    due = start
  } else {
    const monthsSinceStart = currentMonth - startMonth
    const dueMonth = cycleMonths === 1
      ? currentMonth
      : startMonth + Math.floor(monthsSinceStart / cycleMonths) * cycleMonths
    due = makeDateFromMonthSerial(dueMonth, start.getDate())
  }
  return paymentInfo(due, today)
}

function paymentInfo(due: Date, today: Date): MonthlyFinancePaymentInfo {
  const comparison = compareDateOnly(today, due)
  return {
    date: formatDateOnly(due),
    status: comparison > 0 ? 'paid' : comparison === 0 ? 'today' : 'pending',
  }
}

function parseDateOnly(value?: string): Date | null {
  const match = String(value || '').match(/^(\d{4})-(\d{2})-(\d{2})$/)
  if (!match) {
    return null
  }
  const year = Number(match[1])
  const month = Number(match[2]) - 1
  const day = Number(match[3])
  if (!Number.isFinite(year) || !Number.isFinite(month) || !Number.isFinite(day)) {
    return null
  }
  return makeDate(year, month, day)
}

function todayDateOnly(): Date {
  const now = new Date()
  return new Date(now.getFullYear(), now.getMonth(), now.getDate())
}

function monthSerial(date: Date): number {
  return date.getFullYear() * 12 + date.getMonth()
}

function makeDateFromMonthSerial(serial: number, day: number): Date {
  return makeDate(Math.floor(serial / 12), serial % 12, day)
}

function makeDate(year: number, month: number, day: number): Date {
  return new Date(year, month, Math.min(day, daysInMonth(year, month)))
}

function daysInMonth(year: number, month: number): number {
  return new Date(year, month + 1, 0).getDate()
}

function compareDateOnly(left: Date, right: Date): number {
  return Number(left) - Number(right)
}

function formatDateOnly(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

function billingCycleMonths(cycle?: VPSRenewalConfig['cost_cycle']): number {
  switch (cycle) {
    case 'quarter':
      return 3
    case 'semiannual':
      return 6
    case 'year':
      return 12
    default:
      return 1
  }
}

function normalizeBillingCycleValue<T extends string | undefined>(cycle: T): 'month' | 'quarter' | 'semiannual' | 'year' {
  return cycle === 'quarter' || cycle === 'semiannual' || cycle === 'year' ? cycle : 'month'
}

function convertCurrency(amount: number, from: CurrencyCode, to: CurrencyCode, exchangeRates: ExchangeRatesState): number | null {
  if (from === to) {
    return amount
  }
  const fromRate = currencyRate(from, exchangeRates)
  const toRate = currencyRate(to, exchangeRates)
  if (!fromRate || !toRate) {
    return null
  }
  return (amount / fromRate) * toRate
}

function currencyRate(currency: CurrencyCode, exchangeRates: ExchangeRatesState): number | undefined {
  return exchangeRates.rates[currency === 'USDT' ? 'USD' : currency]
}

export function normalizeCurrencyCode(value?: string): CurrencyCode {
  const upper = (value || DEFAULT_COST_CURRENCY).trim().toUpperCase()
  return upper === 'USDT' || /^[A-Z]{3}$/.test(upper) ? upper : DEFAULT_COST_CURRENCY
}

export function mergeCurrencyOptions(currencies: string[]): CurrencyCode[] {
  const merged = new Set([...COMMON_COST_CURRENCIES, ...currencies.map((currency) => normalizeCurrencyCode(currency))])
  return Array.from(merged).sort((left, right) => {
    const leftCommonIndex = COMMON_COST_CURRENCIES.indexOf(left)
    const rightCommonIndex = COMMON_COST_CURRENCIES.indexOf(right)
    if (leftCommonIndex >= 0 || rightCommonIndex >= 0) {
      return (leftCommonIndex >= 0 ? leftCommonIndex : Number.MAX_SAFE_INTEGER) - (rightCommonIndex >= 0 ? rightCommonIndex : Number.MAX_SAFE_INTEGER)
    }
    return left.localeCompare(right)
  })
}

export function defaultExchangeRatesState(): ExchangeRatesState {
  return {
    base: 'EUR',
    date: '',
    rates: { EUR: 1 },
    loading: false,
    error: '',
  }
}

export function readStoredCostCurrency(): CurrencyCode {
  try {
    return normalizeCurrencyCode(window.localStorage.getItem(COST_CURRENCY_STORAGE_KEY) || DEFAULT_COST_CURRENCY)
  } catch {
    return DEFAULT_COST_CURRENCY
  }
}

export function formatMoney(value: number, currency: CurrencyCode): string {
  if (currency === 'USDT') {
    return `USDT ${value.toFixed(2)}`
  }
  try {
    return new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency,
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(value)
  } catch {
    return `${currency} ${value.toFixed(2)}`
  }
}
