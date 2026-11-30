import type { DashboardAgentView, DashboardTagView } from '../types'
import { agentHealthCategory, type AgentHealthCategory, type AgentHealthFilter } from './agentHealth'
import { classificationCountry } from './agentClassification'
import { agentMatchesSearch } from './agentSearch'
import type { AgentViewMode } from './appHelperTypes'

export interface AgentListProps {
  agents: DashboardAgentView[]
  loading: boolean
  error: string
  selectedTag: string
  healthFilter: AgentHealthFilter
  selectedAgentId: string
  tagFilterOptions: DashboardTagView[]
  viewMode: AgentViewMode
  panelExpanded: boolean
  topologyVisible: boolean
  restrictedView?: boolean
  canManageConfig?: boolean
  agentDeleteLoading?: boolean
  onToggleViewMode: () => void
  onToggleTopology: () => void
  onRefresh: () => void
  onSelectTag: (tag: string) => void
  onHealthFilterChange: (filter: AgentHealthFilter) => void
  onSelectAgent: (agentID: string, active: boolean) => void
  onDeleteAgent?: (agentID: string) => void
  searchText: string
  onSearchTextChange: (value: string) => void
}

export function filterAssetAgents(agents: DashboardAgentView[], filters: {
  health: AgentHealthCategory[]
  tags: string[]
  purposes: string[]
  countries: string[]
  search: string
}): DashboardAgentView[] {
  return agents.filter(agent => {
    const purposes = agent.entry?.classification?.purposes ?? []
    return (
      (!filters.health.length || filters.health.includes(agentHealthCategory(agent))) &&
      (!filters.tags.length || filters.tags.some(tag => agent.tags?.includes(tag))) &&
      (!filters.purposes.length || filters.purposes.some(purpose =>
        purpose === 'unclassified' ? !purposes.length : purposes.includes(purpose))) &&
      (!filters.countries.length || filters.countries.includes(classificationCountry(agent))) &&
      agentMatchesSearch(agent, filters.search)
    )
  })
}
