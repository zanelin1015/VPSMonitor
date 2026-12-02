import { useId } from 'react'
import { Alert, AutoComplete, Button, Card, Col, Collapse, Empty, Input, InputNumber, Row, Select, Space, Switch, Table, Tag, Typography } from 'antd'
import { DeleteOutlined, PlusOutlined, SaveOutlined } from '@ant-design/icons'
import type { AgentEntryConfig, AgentEntryMapping, XUINodeView } from '../types'
import { entryAccessLabel, entryMappingScope, entryTargets, entryUsesDockerMapping, formatEntryEndpoint, normalizeEntryAccess, publicMappingIsActive, resolveEntryEndpoint, validateEntryConnection, type EntryScope } from '../lib/entryConnection'
import { listPagination } from '../lib/pagination'
import './EntryConnectionSection.css'

const { Text, Title } = Typography

export type EntryConnectionMode = 'connection' | EntryScope

interface Props {
  mode?: EntryConnectionMode
  entry: AgentEntryConfig
  nodes: XUINodeView[]
  fallbackHost: string
  domainOptions: { value: string }[]
  addressText: string
  saving: boolean
  onChange: (patch: Partial<AgentEntryConfig>) => void
  onAddressTextChange: (text: string) => void
  onSave: () => void
}

const scopeTitles = { public: '公网端口映射', ix: 'IX 端口映射', docker: 'Docker 宿主机端口' }

export function EntryConnectionSection({ mode = 'connection', entry, nodes, fallbackHost, domainOptions, addressText, saving, onChange, onAddressTextChange, onSave }: Props) {
  const id = useId()
  const connection = normalizeEntryAccess(entry.connection)
  const mappings = entry.mappings || []
  const targets = entryTargets(entry, nodes)
  const error = validateEntryConnection(entry)
  const publicAccess = connection.public_access || 'direct'
  const publicEnabled = publicAccess !== 'none'
  const configuredHost = entry.import_domain || fallbackHost
  const legacyRows = mappings.filter((row) => !row.use_for_export)
  const visibleRows = mappings.flatMap((row, index) => row.use_for_export && entryMappingScope(row) === mode && (mode !== 'public' || publicMappingIsActive(entry, row)) ? [{ row, index }] : [])
  const selectableTargets = mode === 'docker' ? targets.filter((target) => target.type === 'xui') : targets
  const update = (index: number, patch: Partial<AgentEntryMapping>) => onChange({ mappings: mappings.map((row, i) => i === index ? { ...row, ...patch } : row) })
  const remove = (index: number) => onChange({ mappings: mappings.filter((_, i) => i !== index) })
  const add = (scope: EntryScope) => onChange({ mappings: [...mappings, { scope: scope === 'public' && publicAccess !== 'nat' ? undefined : scope, use_for_export: true, target_type: 'xui', transport: 'tcp' }] })
  const changePublicAccess = (value: 'none' | 'direct' | 'nat') => onChange({
    connection: { ...connection, public_access: value },
    ...(publicAccess === 'nat' && value !== 'nat' ? {
      mappings: mappings.map((row) => row.use_for_export && !row.scope ? { ...row, scope: 'public' } : row),
    } : {}),
  })
  const bind = (index: number, key: string) => {
    const target = selectableTargets.find((item) => `${item.type}:${item.id}` === key)
    if (target) update(index, { target_type: target.type, target_id: target.id, internal_port: target.port, transport: target.transport, protocol: target.protocol })
  }

  return (
    <Card className="config-section-card entry-connection" bordered={false}>
      <div className="section-title-row">
        <Space>
          <Title level={4}>{mode === 'connection' ? '连接设置' : scopeTitles[mode]}</Title>
          {mode === 'connection' && <Tag color="blue">{entryAccessLabel(connection)}</Tag>}
        </Space>
        <Button type="primary" icon={<SaveOutlined />} loading={saving} disabled={!!error} onClick={onSave}>保存连接配置</Button>
      </div>

      {mode === 'connection' ? <>
        <Row gutter={[16, 16]}>
          <Col xs={24} md={12}>
            <label htmlFor={`${id}-public`}>公网入口</label>
            <Select id={`${id}-public`} value={publicAccess} options={[
              { value: 'none', label: '无' },
              { value: 'direct', label: '直连' },
              { value: 'nat', label: 'NAT' },
            ]} onChange={changePublicAccess} />
            <Text type="secondary" className="entry-connection-hint">根据公网入站路径选择。经供应商或上游网关做端口映射时选 NAT。</Text>
          </Col>
          <Col xs={24} md={12}>
            <label htmlFor={`${id}-ix`}>IX 入口</label>
            <Switch id={`${id}-ix`} checked={!!connection.ix_enabled} checkedChildren="启用" unCheckedChildren="关闭" onChange={(value) => onChange({ connection: { ...connection, ix_enabled: value } })} />
            <Text type="secondary" className="entry-connection-hint">适用于具备对应 IX 路由的成员网络。</Text>
          </Col>
          {publicEnabled && <Col xs={24} md={12}>
            <label htmlFor={`${id}-host`}>公网入口域名 / IP</label>
            <AutoComplete id={`${id}-host`} allowClear value={connection.public_address || ''} options={domainOptions} placeholder={publicAccess === 'nat' ? '填写供应商提供的入口地址' : configuredHost || '填写公网入口地址'} onChange={(value) => onChange({ connection: { ...connection, public_address: value } })} />
          </Col>}
          {connection.ix_enabled && <Col xs={24} md={12}>
            <label htmlFor={`${id}-ix-address`}>IX 入口地址</label>
            <Input id={`${id}-ix-address`} allowClear value={connection.ix_internal_address || ''} placeholder="填写成员网络可达的入口 IP 或域名" onChange={(event) => onChange({ connection: { ...connection, ix_internal_address: event.target.value } })} />
          </Col>}
        </Row>

        {(publicEnabled || connection.ix_enabled) && <div className="entry-connection-preview-table">
          <Title level={5}>入口预览</Title>
          <Table size="small" pagination={listPagination} dataSource={targets} rowKey={(target) => `${target.type}:${target.id}`} scroll={{ x: 550 }} columns={[
            { title: '节点 / 转发入口', dataIndex: 'name' },
            { title: '监听端口', dataIndex: 'port', width: 100 },
            ...(publicEnabled ? [{ title: '公网入口', render: (_: unknown, target: typeof targets[number]) => <EndpointPreview endpoint={resolveEntryEndpoint(entry, target, configuredHost)} /> }] : []),
            ...(connection.ix_enabled ? [{ title: 'IX 入口', render: (_: unknown, target: typeof targets[number]) => <EndpointPreview endpoint={resolveEntryEndpoint(entry, target, '', 'ix')} /> }] : []),
          ]} locale={{ emptyText: '等待节点上报或配置转发规则。' }} />
        </div>}

        <Collapse items={[{
          key: 'legacy',
          label: `原有地址与拓扑映射 (${legacyRows.length})`,
          children: <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <div><label htmlFor={`${id}-legacy-domain`}>原有导入域名</label><AutoComplete id={`${id}-legacy-domain`} value={entry.import_domain || ''} options={domainOptions} allowClear onChange={(value) => onChange({ import_domain: value })} /></div>
            <div><label htmlFor={`${id}-addresses`}>拓扑入口地址（每行一个）</label><Input.TextArea id={`${id}-addresses`} rows={3} value={addressText} onChange={(event) => onAddressTextChange(event.target.value)} /></div>
            {mappings.map((row, index) => !row.use_for_export && <div className="entry-connection-legacy" key={index}>
              <Text>{row.address}:{row.external_port} → :{row.internal_port || row.external_port} · {row.protocol}</Text>
              <Button size="small" danger onClick={() => remove(index)}>删除</Button>
            </div>)}
          </Space>,
        }]} />
      </> : <>
        <Text type="secondary">{mode === 'public' ? '登记供应商或上游网关已配置的公网端口映射。' : mode === 'ix' ? '默认使用监听端口。IX 侧存在额外端口映射时在此登记。' : '登记 x-ui 容器映射到宿主机的端口，公网和 IX 入口共用。'}</Text>
        <div className="section-title-row">
          <Title level={5}>节点映射 <Text type="secondary">({visibleRows.length})</Text></Title>
          <Button icon={<PlusOutlined />} onClick={() => add(mode)}>添加映射</Button>
        </div>
        {!visibleRows.length && <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={mode === 'docker' ? '登记新的宿主机端口。已有公网配置中的宿主机端口仍可使用。' : mode === 'ix' ? '暂无额外的 IX 端口映射' : '暂无公网端口映射'} />}
        <div className="entry-connection-mappings">
          {visibleRows.map(({ row, index }) => {
            const key = `${row.target_type}:${row.target_id}`
            const target = selectableTargets.find((item) => `${item.type}:${item.id}` === key)
            const fieldID = `${id}-${index}`
            const showExternalPort = mode === 'ix' || (mode === 'public' && publicAccess === 'nat')
            const usesLegacyHostPort = mode === 'public' && entryUsesDockerMapping(entry, row.target_type) && !mappings.some((other) => other.use_for_export && other.scope === 'docker' && other.target_type === row.target_type && other.target_id === row.target_id)
            return <div className="entry-connection-mapping" key={index}>
              <div className="entry-connection-mapping-head">
                <Text strong>{target?.name || '选择节点'}</Text>
                <Button danger size="small" icon={<DeleteOutlined />} onClick={() => remove(index)}>删除</Button>
              </div>
              <Row gutter={[12, 12]}>
                <Col xs={24} lg={8}>
                  <label htmlFor={`${fieldID}-target`}>绑定节点</label>
                  <Select id={`${fieldID}-target`} showSearch optionFilterProp="label" value={row.target_id ? key : undefined} placeholder="选择 x-ui 入站或转发入口" options={[
                    ...selectableTargets.map((item) => ({ value: `${item.type}:${item.id}`, label: `${item.type === 'xui' ? 'x-ui' : item.type.toUpperCase()} · ${item.name} · :${item.port}` })),
                    ...(row.target_id && !target ? [{ value: key, label: `节点已不存在 · ${row.target_id}`, disabled: true }] : []),
                  ]} onChange={(value) => bind(index, value)} />
                </Col>
                <Col xs={12} lg={4}>
                  <label htmlFor={`${fieldID}-internal`}>{mode === 'docker' ? '容器内监听端口' : '监听端口'}</label>
                  <InputNumber id={`${fieldID}-internal`} disabled value={row.internal_port || undefined} />
                  {target && target.port !== row.internal_port && <Button type="link" size="small" onClick={() => bind(index, key)}>更新为 {target.port}</Button>}
                </Col>
                {mode === 'docker' && <Col xs={12} lg={4}>
                  <label htmlFor={`${fieldID}-host`}>宿主机端口</label>
                  <InputNumber id={`${fieldID}-host`} min={1} max={65535} precision={0} value={row.host_port || undefined} onChange={(value) => update(index, { host_port: Number(value || 0) })} />
                </Col>}
                {showExternalPort && <Col xs={12} lg={4}>
                  <label htmlFor={`${fieldID}-external`}>{mode === 'ix' ? 'IX 入口端口' : '公网端口'}</label>
                  <InputNumber id={`${fieldID}-external`} min={1} max={65535} precision={0} value={row.external_port || undefined} onChange={(value) => update(index, { external_port: Number(value || 0) })} />
                </Col>}
                <Col xs={12} lg={4}>
                  <label htmlFor={`${fieldID}-transport`}>传输协议</label>
                  <Select id={`${fieldID}-transport`} value={row.transport || 'tcp'} options={[{ value: 'tcp', label: 'TCP' }, { value: 'udp', label: 'UDP' }, { value: 'both', label: 'TCP + UDP' }]} onChange={(value) => update(index, { transport: value })} />
                </Col>
                {mode === 'public' && <>
                  <Col xs={24} lg={8}>
                    <label htmlFor={`${fieldID}-address`}>独立公网入口（可选）</label>
                    <Input id={`${fieldID}-address`} value={row.address || ''} placeholder="沿用连接设置中的公网地址" onChange={(event) => update(index, { address: event.target.value })} />
                  </Col>
                  <Col xs={12} lg={4}>
                    <label htmlFor={`${fieldID}-default`}>默认导出入口</label>
                    <Switch id={`${fieldID}-default`} checked={!!row.default_export} onChange={(checked) => onChange({
                      mappings: mappings.map((other, i) => i === index ? { ...other, default_export: checked } : checked && entryMappingScope(other) === 'public' && other.target_type === row.target_type && other.target_id === row.target_id ? { ...other, default_export: false } : other),
                    })} />
                  </Col>
                </>}
                <Col xs={24} lg={8}>
                  <label htmlFor={`${fieldID}-note`}>备注</label>
                  <Input id={`${fieldID}-note`} value={row.note || ''} onChange={(event) => update(index, { note: event.target.value })} />
                </Col>
              </Row>
              {usesLegacyHostPort && <Text type="secondary" className="entry-connection-hint">{row.host_port ? `沿用已登记的宿主机端口 ${row.host_port}` : '请先在「X-UI → 配置 → Docker 宿主机端口」登记此节点。'}</Text>}
            </div>
          })}
        </div>
        {mode === 'public' && legacyRows.length > 0 && <Collapse items={[{ key: 'legacy', label: `原有拓扑映射 (${legacyRows.length})`, children: <Space direction="vertical" style={{ width: '100%' }}>
          {mappings.map((row, index) => !row.use_for_export && <div className="entry-connection-legacy" key={index}>
            <Text>{row.address}:{row.external_port} → :{row.internal_port || row.external_port}</Text>
            <Button size="small" onClick={() => update(index, { scope: publicAccess === 'nat' ? 'public' : undefined, use_for_export: true, target_type: 'xui', target_id: '', transport: 'tcp' })}>用于公网导出</Button>
          </div>)}
        </Space> }]} />}
      </>}
      {error && <Alert type="error" showIcon message={error} />}
    </Card>
  )
}

function EndpointPreview({ endpoint }: { endpoint: ReturnType<typeof resolveEntryEndpoint> }) {
  return endpoint.error
    ? <Text type="warning">{endpoint.error}</Text>
    : <Text copyable>{formatEntryEndpoint(endpoint)}</Text>
}
