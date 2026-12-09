export const carrierNames = { telecom: '电信', unicom: '联通', mobile: '移动' }
export type NetworkCarrier = keyof typeof carrierNames

export const routeDirections = {
  forward: { name: '去程', path: '国内探针 → Client' },
  return: { name: '回程', path: 'Client → 国内目标' },
} as const

export const routePathStatusLabels = { completed: '已完成', failed: '检测失败', unreachable: '目标未响应' } as const

export interface AgentRoutePathSummary {
  ip_version?: 4 | 6
  carrier: NetworkCarrier
  direction: keyof typeof routeDirections
  lines?: string[]
  status: keyof typeof routePathStatusLabels
}

const chineseCities: ReadonlyMap<string, string> = new Map([
  ['beijing', '北京'],
  ['changsha', '长沙'],
  ['chengdu', '成都'],
  ['chongqing', '重庆'],
  ['dalian', '大连'],
  ['dongguan', '东莞'],
  ['fuzhou', '福州'],
  ['guangzhou', '广州'],
  ['guilin', '桂林'],
  ['guiyang', '贵阳'],
  ['hangzhou', '杭州'],
  ['huangca', '黄礤'],
  ['jinan', '济南'],
  ['nanchang', '南昌'],
  ['nanjing', '南京'],
  ['nanning', '南宁'],
  ['ningbo', '宁波'],
  ['puyang', '濮阳'],
  ['shanghai', '上海'],
  ['shenzhen', '深圳'],
  ['shiyan', '十堰'],
  ['taishan', '台山'],
  ['wuhan', '武汉'],
  ['wuhu', '芜湖'],
  ['wuxi', '无锡'],
  ['xian', '西安'],
  ['zhengzhou', '郑州'],
])

export function formatProbeCity(city?: string) {
  const name = city?.trim() || ''
  const key = name.toLowerCase().replace(/['’\s-]/g, '')
  return chineseCities.get(key) ?? name
}

export function formatProbeName(carrier: NetworkCarrier, city?: string) {
  const location = formatProbeCity(city)
  return location ? location + ' · ' + carrierNames[carrier] : carrierNames[carrier]
}
