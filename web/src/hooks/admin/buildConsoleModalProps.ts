import type { ConsoleModalsProps } from '../../components/ConsoleModals'
import type { useAdminSession } from '../useAdminSession'
import type { useAdminSystemTools } from '../useAdminSystemTools'
import type { useAdminNavigationState } from './useAdminNavigationState'
import type { useAgentDetailData } from './useAgentDetailData'
import type { useDashboardData } from './useDashboardData'
import type { useXUIActionComposer } from './useXUIActionComposer'

type Options = Pick<
  ReturnType<typeof useAdminSession>,
  | 'accountForm'
  | 'accountModalOpen'
  | 'accountSaving'
  | 'adminUser'
  | 'setAccountForm'
  | 'setAccountModalOpen'
  | 'saveAccount'
> &
  Pick<ReturnType<typeof useDashboardData>, 'agents'> &
  Pick<
    ReturnType<typeof useAdminSystemTools>,
    | 'clientInstallCommandKind'
    | 'clientInstallForm'
    | 'clientInstallLoading'
    | 'clientInstallModalOpen'
    | 'clientInstallSaving'
    | 'clientInstallCommand'
    | 'clientOpenWrtCommand'
    | 'clientWindowsCMDCommand'
    | 'clientWindowsPowerShellCommand'
    | 'editingTelegramBotId'
    | 'telegramBotForm'
    | 'telegramBotModalOpen'
    | 'telegramBotSaving'
    | 'telegramBots'
    | 'telegramBotsLoading'
    | 'updateLatestError'
    | 'updateLatestInfo'
    | 'updateLatestLoading'
    | 'updateLoading'
    | 'updateModalOpen'
    | 'setClientInstallCommandKind'
    | 'setClientInstallForm'
    | 'setClientInstallModalOpen'
    | 'setTelegramBotModalOpen'
    | 'setUpdateModalOpen'
    | 'copyClientInstallCommand'
    | 'deleteTelegramBot'
    | 'loadUpdateLatestInfo'
    | 'loadTelegramBots'
    | 'saveClientInstallSettings'
    | 'saveTelegramBot'
    | 'setTelegramBotForm'
    | 'setEditingTelegramBotId'
    | 'testTelegramBot'
    | 'updateAllClientsOnline'
    | 'updateServerOnline'
  > &
  Pick<ReturnType<typeof useAdminNavigationState>, 'selectedAgentId'> &
  Pick<
    ReturnType<typeof useXUIActionComposer>,
    | 'importURLClient'
    | 'nodeImportTarget'
    | 'setNodeImportTarget'
    | 'outboundActionForm'
    | 'outboundSourceLoading'
    | 'outboundSourceOverview'
    | 'routingActionForm'
    | 'xuiActionKind'
    | 'xuiActionModalOpen'
    | 'xuiActionSaving'
    | 'addClientActionForm'
    | 'addClientActionInbounds'
    | 'setImportURLClient'
    | 'setXUIActionModalOpen'
    | 'setXUIActionAgentId'
    | 'setAddClientActionInbounds'
    | 'copyImportURL'
    | 'createXUIAction'
    | 'setAddClientActionForm'
    | 'setOutboundActionForm'
    | 'setRoutingActionForm'
    | 'setXUIActionKind'
  > &
  Pick<ReturnType<typeof useAgentDetailData>, 'overview'>

export function buildConsoleModalProps({
  accountForm,
  accountModalOpen,
  accountSaving,
  agents,
  adminUser,
  clientInstallCommandKind,
  clientInstallForm,
  clientInstallLoading,
  clientInstallModalOpen,
  clientInstallSaving,
  clientInstallCommand,
  clientOpenWrtCommand,
  clientWindowsCMDCommand,
  clientWindowsPowerShellCommand,
  editingTelegramBotId,
  importURLClient,
  nodeImportTarget,
  setNodeImportTarget,
  outboundActionForm,
  outboundSourceLoading,
  outboundSourceOverview,
  overview,
  routingActionForm,
  selectedAgentId,
  telegramBotForm,
  telegramBotModalOpen,
  telegramBotSaving,
  telegramBots,
  telegramBotsLoading,
  updateLatestError,
  updateLatestInfo,
  updateLatestLoading,
  updateLoading,
  updateModalOpen,
  xuiActionKind,
  xuiActionModalOpen,
  xuiActionSaving,
  addClientActionForm,
  addClientActionInbounds,
  setAccountForm,
  setClientInstallCommandKind,
  setClientInstallForm,
  setAccountModalOpen,
  setClientInstallModalOpen,
  setImportURLClient,
  setTelegramBotModalOpen,
  setUpdateModalOpen,
  setXUIActionModalOpen,
  setXUIActionAgentId,
  setAddClientActionInbounds,
  copyClientInstallCommand,
  copyImportURL,
  deleteTelegramBot,
  loadUpdateLatestInfo,
  loadTelegramBots,
  saveAccount,
  saveClientInstallSettings,
  saveTelegramBot,
  createXUIAction,
  setTelegramBotForm,
  setEditingTelegramBotId,
  testTelegramBot,
  updateAllClientsOnline,
  setAddClientActionForm,
  setOutboundActionForm,
  setRoutingActionForm,
  updateServerOnline,
  setXUIActionKind,
}: Options): ConsoleModalsProps {
  return {
    accountForm,
    accountModalOpen,
    accountSaving,
    agents,
    adminUser,
    clientInstallCommandKind,
    clientInstallForm,
    clientInstallLoading,
    clientInstallModalOpen,
    clientInstallSaving,
    clientInstallLinuxCommand: clientInstallCommand,
    clientInstallOpenWrtCommand: clientOpenWrtCommand,
    clientInstallWindowsCMDCommand: clientWindowsCMDCommand,
    clientInstallWindowsPowerShellCommand: clientWindowsPowerShellCommand,
    editingTelegramBotId,
    importURLClient,
    nodeImportTarget,
    onNodeImportTargetChange: setNodeImportTarget,
    outboundActionForm,
    outboundSourceLoading,
    outboundSourceOverview,
    overview,
    routingActionForm,
    selectedAgentId,
    telegramBotForm,
    telegramBotModalOpen,
    telegramBotSaving,
    telegramBots,
    telegramBotsLoading,
    updateLatestError,
    updateLatestInfo,
    updateLatestLoading,
    updateLoading,
    updateModalOpen,
    xuiActionKind,
    xuiActionModalOpen,
    xuiActionSaving,
    addClientActionForm,
    addClientActionInbounds,
    onAccountFormChange: setAccountForm,
    onClientInstallCommandKindChange: setClientInstallCommandKind,
    onClientInstallFormChange: setClientInstallForm,
    onCloseAccount: () => setAccountModalOpen(false),
    onCloseClientInstall: () => setClientInstallModalOpen(false),
    onCloseImportURL: () => setImportURLClient(null),
    onCloseTelegramBot: () => setTelegramBotModalOpen(false),
    onCloseUpdateModal: () => setUpdateModalOpen(false),
    onCloseXUIActionModal: () => {
      setXUIActionModalOpen(false)
      setXUIActionAgentId('')
      setAddClientActionInbounds([])
    },
    onCopyClientInstallCommand: (command) => void copyClientInstallCommand(command),
    onCopyImportURL: (client) => void copyImportURL(client),
    onDeleteTelegramBot: (id) => void deleteTelegramBot(id),
    onRefreshLatestUpdate: () => void loadUpdateLatestInfo(),
    onRefreshTelegramBots: () => void loadTelegramBots(),
    onSaveAccount: () => void saveAccount(),
    onSaveClientInstallSettings: () => void saveClientInstallSettings(),
    onSaveTelegramBot: saveTelegramBot,
    onSubmitXUIAction: () => void createXUIAction(),
    onTelegramBotFormChange: setTelegramBotForm,
    onTelegramBotEditIDChange: setEditingTelegramBotId,
    onTestTelegramBot: (id) => void testTelegramBot(id),
    onUpdateAllClients: () => updateAllClientsOnline(),
    onForceUpdateAllClients: () => updateAllClientsOnline(true),
    onUpdateAddClientActionForm: setAddClientActionForm,
    onUpdateOutboundActionForm: setOutboundActionForm,
    onUpdateRoutingActionForm: setRoutingActionForm,
    onUpdateServer: () => void updateServerOnline(),
    onXUIActionKindChange: setXUIActionKind,
  }
}
