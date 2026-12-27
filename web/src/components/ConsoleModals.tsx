import type { Dispatch, SetStateAction } from 'react'

import type {
  AdminUser,
  DashboardAgentView,
  TelegramBot,
  UpdateLatestInfo,
  UpdateResponse,
  XUIClientView,
  XUINodeView,
  XUIOverview,
} from '../types'
import type {
  ClientInstallCommandForm,
  ClientInstallCommandKind,
  TelegramBotForm,
  XUIAddClientActionForm,
  XUIOutboundActionForm,
  XUIRoutingActionForm,
} from '../lib/appHelpers'
import {
  AccountSettingsModal,
  ClientInstallModal,
  ImportURLModal,
  SystemUpdateModal,
  TelegramBotSettingsModal,
  XUIActionModal,
} from './AdminModals'
import type { NodeImportTarget } from '../lib/nodeImport'

interface AccountFormState {
  current_password: string
  new_username: string
  new_password: string
  confirm_password: string
  avatar_url: string
}

export interface ConsoleModalsProps {
  accountForm: AccountFormState
  accountModalOpen: boolean
  accountSaving: boolean
  agents: DashboardAgentView[]
  adminUser: AdminUser | null
  clientInstallCommandKind: ClientInstallCommandKind
  clientInstallForm: ClientInstallCommandForm
  clientInstallLoading: boolean
  clientInstallModalOpen: boolean
  clientInstallSaving: boolean
  clientInstallLinuxCommand: string
  clientInstallOpenWrtCommand: string
  clientInstallWindowsCMDCommand: string
  clientInstallWindowsPowerShellCommand: string
  editingTelegramBotId: number | null
  importURLClient: XUIClientView | null
  nodeImportTarget: NodeImportTarget
  onNodeImportTargetChange: (target: NodeImportTarget) => void
  addClientActionForm: XUIAddClientActionForm
  addClientActionInbounds: XUINodeView[]
  outboundActionForm: XUIOutboundActionForm
  outboundSourceLoading: boolean
  outboundSourceOverview: XUIOverview | null
  overview: XUIOverview | null
  routingActionForm: XUIRoutingActionForm
  selectedAgentId: string
  telegramBotForm: TelegramBotForm
  telegramBotModalOpen: boolean
  telegramBotSaving: boolean
  telegramBots: TelegramBot[]
  telegramBotsLoading: boolean
  updateLatestError: string
  updateLatestInfo: UpdateLatestInfo | null
  updateLatestLoading: boolean
  updateLoading: boolean
  updateModalOpen: boolean
  xuiActionKind: string
  xuiActionModalOpen: boolean
  xuiActionSaving: boolean
  onAccountFormChange: Dispatch<SetStateAction<AccountFormState>>
  onClientInstallCommandKindChange: Dispatch<SetStateAction<ClientInstallCommandKind>>
  onClientInstallFormChange: Dispatch<SetStateAction<ClientInstallCommandForm>>
  onCloseAccount: () => void
  onCloseClientInstall: () => void
  onCloseImportURL: () => void
  onCloseTelegramBot: () => void
  onCloseUpdateModal: () => void
  onCloseXUIActionModal: () => void
  onCopyClientInstallCommand: (command: string) => void
  onCopyImportURL: (client: XUIClientView) => void
  onDeleteTelegramBot: (id: number) => void
  onRefreshLatestUpdate: () => void
  onRefreshTelegramBots: () => void
  onSaveAccount: () => void
  onSaveClientInstallSettings: () => void
  onSaveTelegramBot: () => void
  onSubmitXUIAction: () => void
  onTelegramBotFormChange: Dispatch<SetStateAction<TelegramBotForm>>
  onTelegramBotEditIDChange: Dispatch<SetStateAction<number | null>>
  onTestTelegramBot: (id: number) => void
  onUpdateAllClients: () => Promise<UpdateResponse | null>
  onForceUpdateAllClients: () => Promise<UpdateResponse | null>
  onUpdateAddClientActionForm: Dispatch<SetStateAction<XUIAddClientActionForm>>
  onUpdateOutboundActionForm: Dispatch<SetStateAction<XUIOutboundActionForm>>
  onUpdateRoutingActionForm: Dispatch<SetStateAction<XUIRoutingActionForm>>
  onUpdateServer: () => void
  onXUIActionKindChange: Dispatch<SetStateAction<string>>
}

export function ConsoleModals(props: ConsoleModalsProps) {
  const {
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
    clientInstallLinuxCommand,
    clientInstallOpenWrtCommand,
    clientInstallWindowsCMDCommand,
    clientInstallWindowsPowerShellCommand,
    editingTelegramBotId,
    importURLClient,
    nodeImportTarget,
    onNodeImportTargetChange,
    addClientActionForm,
    addClientActionInbounds,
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
    onAccountFormChange,
    onClientInstallCommandKindChange,
    onClientInstallFormChange,
    onCloseAccount,
    onCloseClientInstall,
    onCloseImportURL,
    onCloseTelegramBot,
    onCloseUpdateModal,
    onCloseXUIActionModal,
    onCopyClientInstallCommand,
    onCopyImportURL,
    onDeleteTelegramBot,
    onRefreshLatestUpdate,
    onRefreshTelegramBots,
    onSaveAccount,
    onSaveClientInstallSettings,
    onSaveTelegramBot,
    onSubmitXUIAction,
    onTelegramBotFormChange,
    onTelegramBotEditIDChange,
    onTestTelegramBot,
    onUpdateAllClients,
    onForceUpdateAllClients,
    onUpdateAddClientActionForm,
    onUpdateOutboundActionForm,
    onUpdateRoutingActionForm,
    onUpdateServer,
    onXUIActionKindChange,
  } = props

  return (
    <>
      <SystemUpdateModal
        open={updateModalOpen}
        loading={updateLoading}
        latestLoading={updateLatestLoading}
        latestInfo={updateLatestInfo}
        latestError={updateLatestError}
        onClose={onCloseUpdateModal}
        onRefreshLatest={onRefreshLatestUpdate}
        onUpdateServer={onUpdateServer}
        onUpdateClients={onUpdateAllClients}
        onForceUpdateClients={onForceUpdateAllClients}
      />

      <ClientInstallModal
        open={clientInstallModalOpen}
        loading={clientInstallLoading}
        saving={clientInstallSaving}
        form={clientInstallForm}
        commandKind={clientInstallCommandKind}
        linuxCommand={clientInstallLinuxCommand}
        openWrtCommand={clientInstallOpenWrtCommand}
        windowsPowerShellCommand={clientInstallWindowsPowerShellCommand}
        windowsCMDCommand={clientInstallWindowsCMDCommand}
        onClose={onCloseClientInstall}
        onSave={onSaveClientInstallSettings}
        onCopy={onCopyClientInstallCommand}
        onFormChange={onClientInstallFormChange}
        onCommandKindChange={onClientInstallCommandKindChange}
      />

      <AccountSettingsModal
        passwordOnly={adminUser?.role === 'area_manager'}
        open={accountModalOpen}
        saving={accountSaving}
        form={accountForm}
        onClose={onCloseAccount}
        onSave={onSaveAccount}
        onFormChange={onAccountFormChange}
      />

      <TelegramBotSettingsModal
        areaManager={adminUser?.role === 'area_manager'}
        open={telegramBotModalOpen}
        bots={telegramBots}
        loading={telegramBotsLoading}
        saving={telegramBotSaving}
        editingID={editingTelegramBotId}
        form={telegramBotForm}
        onClose={onCloseTelegramBot}
        onFormChange={onTelegramBotFormChange}
        onSave={onSaveTelegramBot}
        onRefresh={onRefreshTelegramBots}
        onEditIDChange={onTelegramBotEditIDChange}
        onDelete={onDeleteTelegramBot}
        onTest={onTestTelegramBot}
      />

      <XUIActionModal
        open={xuiActionModalOpen}
        saving={xuiActionSaving}
        actionKind={xuiActionKind}
        addClientForm={addClientActionForm}
        addClientInbounds={addClientActionInbounds}
        outboundForm={outboundActionForm}
        routingForm={routingActionForm}
        agents={agents}
        targetAgentID={selectedAgentId}
        currentOverview={overview}
        sourceOverview={outboundSourceOverview}
        sourceLoading={outboundSourceLoading}
        allowCreateOutbound={adminUser?.role !== 'area_manager' || Boolean(adminUser.outbound_create_enabled)}
        authorizedClientNodesOnly={adminUser?.role === 'area_manager'}
        onClose={onCloseXUIActionModal}
        onSubmit={onSubmitXUIAction}
        onActionKindChange={onXUIActionKindChange}
        onAddClientFormChange={onUpdateAddClientActionForm}
        onOutboundFormChange={onUpdateOutboundActionForm}
        onRoutingFormChange={onUpdateRoutingActionForm}
      />

      <ImportURLModal client={importURLClient} target={nodeImportTarget} onTargetChange={onNodeImportTargetChange} onClose={onCloseImportURL} onCopy={onCopyImportURL} />
    </>
  )
}
