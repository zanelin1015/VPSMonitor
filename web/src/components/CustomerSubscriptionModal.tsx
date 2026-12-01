import { Button, Input, Modal, Space, Typography } from 'antd'

const { Text } = Typography

export function CustomerSubscriptionModal({
  open, url, refreshing, onClose, onCopy, onRefresh,
}: {
  open: boolean
  url: string
  refreshing: boolean
  onClose: () => void
  onCopy: () => void
  onRefresh: () => void
}) {
  return (
    <Modal
      className="customer-subscription-modal"
      title="Clash/Mihomo 订阅"
      open={open}
      onCancel={onClose}
      footer={(
        <Space>
          <Button onClick={onClose}>取消</Button>
          <Button
            type="primary"
            disabled={!url}
            onClick={onCopy}
          >
            复制订阅地址
          </Button>
        </Space>
      )}
      width={680}
      destroyOnClose
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <div>
          <Text strong>固定订阅地址</Text>
          <div className="muted-line">同一个地址会自动包含后续新增的已启用授权链路，不需要重新选择节点导出。</div>
        </div>
        <Input value={url} readOnly addonAfter={<Button type="link" onClick={onCopy}>复制</Button>} />
        <Space wrap>
          <Button loading={refreshing} onClick={onRefresh}>刷新订阅链接</Button>
          <Text type="secondary">刷新后旧链接立即失效，新链接长期有效。</Text>
        </Space>
      </Space>
    </Modal>
  )
}
