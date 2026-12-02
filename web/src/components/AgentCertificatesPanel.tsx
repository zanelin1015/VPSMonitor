import { useEffect, useId, useState } from 'react'
import { AutoComplete, Button, Empty, Space, Table, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'

import type { XUILocalCertificate } from '../types'
import type { AgentDetailPanelProps } from './AgentDetailPanel.types'
import { formatDateTime } from '../lib/appHelpers'
import { listPagination } from '../lib/pagination'
import { buildPrimaryDomainOptions, firstCertificateDomainCandidate } from './AgentDetailHelpers'
import { AdminHelpHint } from './AdminHelpHint'

const { Text } = Typography

type AgentCertificatesPanelProps = Pick<AgentDetailPanelProps, 'selectedAgentId' | 'canManageConfig' | 'configSavingSection' | 'onSavePrimaryDomain'> & {
  certificates?: XUILocalCertificate[]
  currentPrimaryDomain: string
}

export function AgentCertificatesPanel({ certificates, currentPrimaryDomain, selectedAgentId, canManageConfig, configSavingSection, onSavePrimaryDomain }: AgentCertificatesPanelProps) {
  const certificateDomainOptions = buildPrimaryDomainOptions(certificates || [])
  const [primaryDomainDraft, setPrimaryDomainDraft] = useState(currentPrimaryDomain)
  const primaryDomainID = useId()

  useEffect(() => {
    setPrimaryDomainDraft(currentPrimaryDomain)
  }, [currentPrimaryDomain, selectedAgentId])

  const certificateColumns: ColumnsType<XUILocalCertificate> = [
    {
      title: '证书',
      key: 'certificate',
      width: 240,
      render: (_, record) => (
        <div>
          <Text strong>{record.name || record.subject || record.id}</Text>
          <div className="muted-line">{record.subject || '-'}</div>
        </div>
      ),
    },
    {
      title: '域名',
      dataIndex: 'dns_names',
      width: 280,
      render: (value?: string[]) => value?.length ? value.join(', ') : '-',
    },
    {
      title: '到期时间',
      dataIndex: 'not_after',
      width: 180,
      render: (value?: string) => formatDateTime(value),
    },
    {
      title: '证书路径',
      dataIndex: 'cert_path',
      width: 260,
      render: (value?: string) => value || '-',
    },
    {
      title: '私钥路径',
      dataIndex: 'key_path',
      width: 260,
      render: (value?: string) => value || '-',
    },
    {
      title: '主域名',
      key: 'primary_domain',
      width: 150,
      fixed: 'right',
      render: (_, record) => {
        const domain = firstCertificateDomainCandidate(record)
        if (!domain) {
          return <Text type="secondary">无域名</Text>
        }
        const selected = currentPrimaryDomain === domain
        return (
          <Button
            size="small"
            type={selected ? 'primary' : 'default'}
            disabled={!canManageConfig || configSavingSection === 'entry'}
            loading={configSavingSection === 'entry' && selected}
            onClick={() => onSavePrimaryDomain(domain)}
          >
            {selected ? '当前主域名' : '设为主域名'}
          </Button>
        )
      },
    },
  ]

  return certificates ? (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Space size={6}>
        <Text strong><label htmlFor={primaryDomainID}>VPS 主域名</label></Text>
        <AdminHelpHint label="查看 VPS 主域名说明" title="单节点链接优先使用保存的主域名。Realm 或 HAProxy 转发节点使用入口机的主域名和监听端口，SNI、Reality 等参数沿用目标节点配置。" />
      </Space>
      <Space.Compact style={{ width: '100%' }}>
        <AutoComplete
          id={primaryDomainID}
          allowClear
          value={primaryDomainDraft}
          options={certificateDomainOptions}
          placeholder="可从证书域名选择，也可以手动输入域名"
          onChange={setPrimaryDomainDraft}
          filterOption={(inputValue, option) => String(option?.value || '').toLowerCase().includes(inputValue.toLowerCase())}
          style={{ width: '100%' }}
          disabled={!canManageConfig}
        />
        <Button
          type="primary"
          loading={configSavingSection === 'entry'}
          disabled={!canManageConfig || configSavingSection === 'entry' || primaryDomainDraft.trim() === currentPrimaryDomain}
          onClick={() => onSavePrimaryDomain(primaryDomainDraft)}
        >
          保存主域名
        </Button>
      </Space.Compact>
      <Text type="secondary">
        {currentPrimaryDomain ? `当前主域名：${currentPrimaryDomain}` : '当前未设置主域名；未设置时会继续按证书域名、入口地址、公网 IP 的顺序回退。'}
      </Text>
      <Table rowKey={(record) => record.id} columns={certificateColumns} dataSource={certificates} pagination={listPagination} scroll={{ x: 1360 }} />
    </Space>
  ) : (
    <Empty description="暂无本机证书数据" />
  )

}
