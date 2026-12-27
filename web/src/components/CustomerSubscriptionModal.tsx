import { Alert, App, Button, Input, Modal, Space, Typography } from 'antd'

const { Text } = Typography

export function CustomerSubscriptionModal({
  open, url, customerName, error, refreshing = false, onClose, onRefresh, onRetry,
}: {
  open: boolean
  url: string
  customerName?: string
  error?: string
  refreshing?: boolean
  onClose: () => void
  onRefresh?: () => void
  onRetry?: () => void
}) {
  const { message } = App.useApp()
  const copyDisabled = !url || refreshing || Boolean(error)

  async function copy() {
    if (copyDisabled) return
    try {
      await navigator.clipboard.writeText(url)
      message.success('Clash/Mihomo 订阅已复制')
      onClose()
    } catch {
      message.error('复制失败，请手动复制')
    }
  }

  return (
    <Modal
      className="customer-subscription-modal"
      title={customerName ? `Clash/Mihomo 订阅 · ${customerName}` : 'Clash/Mihomo 订阅'}
      open={open}
      onCancel={onClose}
      footer={(
        <Space>
          <Button onClick={onClose}>取消</Button>
          <Button type="primary" disabled={copyDisabled} onClick={copy}>复制订阅地址</Button>
        </Space>
      )}
      width={680}
      destroyOnClose
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <div>
          <Text strong>固定订阅地址</Text>
          <div className="muted-line">此地址会自动包含后续新增的已启用授权链路。停用的链路会在下次更新订阅时移除。</div>
        </div>
        {error ? (
          <Alert type="error" message={error} showIcon action={onRetry && <Button size="small" onClick={onRetry}>重试</Button>} />
        ) : (
          <Input value={url} readOnly placeholder="正在获取订阅地址…" aria-label="固定订阅地址"
            addonAfter={<Button type="link" disabled={copyDisabled} onClick={copy}>复制</Button>} />
        )}
        {onRefresh && (
          <Space wrap>
            <Button loading={refreshing} onClick={onRefresh}>刷新订阅链接</Button>
            <Text type="secondary">刷新后旧链接立即失效，新链接长期有效。</Text>
          </Space>
        )}
      </Space>
    </Modal>
  )
}
