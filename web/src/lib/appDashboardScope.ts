import type {
  AreaManagerAdminView,
  ClientServicePeriod,
  DashboardAgentView,
  GlobalDashboardView,
  XUIOverview,
} from '../types'
import type { CurrencyCode, ExchangeRatesState } from './currency'
import { scopeAreaManagersToAgents, summarizeMonthlyFinance } from './currency'
import {
  chainMatchesSelectedTag,
  hasSelectedTag,
  isAgentRunning,
  mergeDashboardTagOptions,
  topologyMatchesSelectedTag,
} from './appHelpers'
import { summarizeDeduplicatedNetwork } from './traffic'
import { clientMatchesSearch } from './agentSearch'

type DashboardScopeInput = {
  agents: DashboardAgentView[]
  dashboardView: GlobalDashboardView | null
  selectedTag: string
  tagOptions: string[]
  currentOverview: XUIOverview | null
  deferredClientSearch: string
  canManageSystem: boolean
  financeAccountsLoaded: boolean
  financeAccountsError: string
  financeMonth: string
  servicePeriods?: { periods: ClientServicePeriod[] | null; error: string }
  financeAreaManagers: AreaManagerAdminView[]
  costCurrency: CurrencyCode
  exchangeRates: ExchangeRatesState
}

export function buildDashboardScope(input: DashboardScopeInput) {
  const {
    agents,
    dashboardView,
    selectedTag,
    tagOptions,
    currentOverview,
    deferredClientSearch,
    canManageSystem,
    financeAccountsLoaded,
    financeAccountsError,
    financeMonth,
    servicePeriods,
    financeAreaManagers,
    costCurrency,
    exchangeRates,
  } = input

  const filteredClients = currentOverview
    ? currentOverview.clients.filter((client) => clientMatchesSearch(client, deferredClientSearch))
    : []

  const filteredAgents = agents.filter((item) => hasSelectedTag(item.tags, selectedTag))
  const tagFilterOptions = mergeDashboardTagOptions(dashboardView?.tags || [], tagOptions)
  const selectedTagView = selectedTag ? dashboardView?.tags.find((tag) => tag.tag === selectedTag) : undefined
  const scopedAgentCount = dashboardView ? selectedTagView?.agent_count ?? filteredAgents.length : filteredAgents.length
  const scopedNodeCount = dashboardView ? selectedTagView?.node_count ?? dashboardView.totals.node_count : 0
  const onlineAgentCount = filteredAgents.filter(isAgentRunning).length
  const offlineAgentCount = Math.max(scopedAgentCount - onlineAgentCount, 0)
  const xuiErrorAgentCount = filteredAgents.filter((agent) => Boolean(agent.summary.last_collection_err)).length
  const filteredTagLinks = (dashboardView?.links || []).filter((link) => topologyMatchesSelectedTag(link, selectedTag))
  const filteredChains = (dashboardView?.client_chains || []).filter((chain) => chainMatchesSelectedTag(chain, selectedTag))
  const scopedNetwork = summarizeDeduplicatedNetwork(filteredAgents, filteredChains)
  const scopedFinanceAreaManagers = scopeAreaManagersToAgents(financeAreaManagers, filteredAgents, Boolean(selectedTag))
  const periods = servicePeriods?.periods
  const agentTags = new Map(agents.map(agent => [agent.agent_id, agent.tags]))
  const scopedPeriods = periods?.filter(period => hasSelectedTag(agentTags.has(period.agent_id) ? agentTags.get(period.agent_id) : period.agent_tags, selectedTag))
  const monthlyFinance = canManageSystem && financeAccountsLoaded && scopedPeriods
    ? {
        ...summarizeMonthlyFinance(filteredAgents, scopedPeriods, costCurrency, exchangeRates, scopedFinanceAreaManagers, financeMonth),
        error: financeAccountsError || undefined,
      }
    : {
        available: false,
        error: servicePeriods?.error || financeAccountsError,
        costTotal: 0,
        costCount: 0,
        revenueTotal: 0,
        revenueCount: 0,
        profitTotal: 0,
        missingRateCount: 0,
        costRows: [],
        revenueRows: [],
      }
  const workbenchNetwork = summarizeDeduplicatedNetwork(agents, dashboardView?.client_chains || [])
  const workbenchMonthlyFinance = canManageSystem && financeAccountsLoaded && periods
    ? {
        ...summarizeMonthlyFinance(agents, periods, costCurrency, exchangeRates, financeAreaManagers, financeMonth),
        error: financeAccountsError || undefined,
      }
    : monthlyFinance

  return {
    filteredAgents,
    filteredChains,
    filteredClients,
    filteredTagLinks,
    monthlyFinance,
    offlineAgentCount,
    onlineAgentCount,
    scopedAgentCount,
    scopedFinanceAreaManagers,
    scopedNetwork,
    scopedNodeCount,
    tagFilterOptions,
    workbenchMonthlyFinance,
    workbenchNetwork,
    xuiErrorAgentCount,
  }
}
