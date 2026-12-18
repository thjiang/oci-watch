type Tone = 'free' | 'full' | 'unknown' | 'error' | 'neutral' | 'unsupported'
interface Row { faultDomain: string, availabilityStatus: string, availableCount: number | null }
interface RequestTrace {
  operation: string
  attempt: number
  durationMs: number
  route: string
  stage: string
  outcome: string
  reason?: string
}
export interface QueryTrace { durationMs: number, requests: RequestTrace[] }
export interface MonitorEvent {
  type: string, time: string, round: number, nextAt?: number, nextIn?: string, reason?: string, newlyAvailable?: string[]
  result?: { trace?: QueryTrace, outcome: string, shapeAvailabilities?: Row[], error?: { kind: string, operation: string, message?: string, httpStatus?: number } }
}
export interface Snapshot {
  warning?: string
  auto?: boolean
  placement?: { stage: string, message: string, ipv4?: string, ipv6?: string }
  mode: 'idle' | 'creating' | 'starting' | 'running' | 'paused' | 'stopped'
  revision: number
  proxy: string
  archive: boolean
  interval: number
  events: MonitorEvent[]
}
export const initial: Snapshot = { mode: 'idle', proxy: 'env', archive: false, revision: -1, interval: 60, events: [] }
export function newer(old: Snapshot, next: Snapshot) {
  return next.revision > old.revision ? next : old
}

const outcomes: Record<string, string> = {
  AVAILABLE: '有容量', OUT_OF_HOST_CAPACITY: '暂无容量', HARDWARE_NOT_SUPPORTED: '硬件不支持',
  SHAPE_NOT_LISTED: '当前可用域未列出目标规格', UNKNOWN: '容量未知', ERROR: '查询失败',
}
const tones: Record<string, Tone> = {
  AVAILABLE: 'free', OUT_OF_HOST_CAPACITY: 'full', HARDWARE_NOT_SUPPORTED: 'unsupported', ERROR: 'error',
}
const notices: Record<string, string> = {
  preflight: '自动创建预检结束，未启动监控', created: 'October 创建成功，监控已停止',
  exists: '已发现同名实例，停止创建', uncertain: '创建状态待核对', rejected: '创建请求被拒绝',
  review: '实例待核验', blocked: '创建已阻止',
  internal: '任务异常中断，已停止', archive: '历史文件写入失败，已停止监控', started: '已开始监控', paused: '已暂停', resumed: '已恢复', user: '已手动停止',
  permanent_error: '不可重试的错误，已停止', failure_limit: '连续五次失败，已停止',
}
export function clock(e: MonitorEvent) { return new Date(e.time).toTimeString().slice(0, 8) }
export function elapsed(ms: number) {
  return ms < 1000 ? ms + ' ms' : (ms / 1000).toFixed(2) + ' s'
}

export function requestDetails(trace?: QueryTrace) {
  return trace?.requests?.map(r => [
    r.operation, '第 ' + r.attempt + ' 次', elapsed(r.durationMs), r.route,
    r.outcome === 'OK' ? '成功' : r.outcome + ' · ' + r.stage, r.reason,
  ].filter(Boolean).join(' · ')) ?? []
}

export function describe(e: MonitorEvent) {
  const result = e.result
  if (!result) return notices[e.reason ?? e.type] ?? '已停止'
  const d = result.error
  const trace = result.trace
  const last = trace?.requests?.at(-1)
  const parts = d ? [d.kind, d.operation, d.httpStatus, d.message] : [
    outcomes[result.outcome] ?? result.outcome,
    e.newlyAvailable?.length && '新增可用 ' + e.newlyAvailable.join('、'),
  ]
  if (d && last && last.operation === d.operation && last.outcome !== 'OK') {
    parts.push(last.reason, last.stage, '尝试 ' + last.attempt + ' 次', last.route)
  } else if (trace?.requests?.some(r => r.attempt > 1)) {
    parts.push('发生重试')
  }
  if (trace) parts.push('耗时 ' + elapsed(trace.durationMs))
  return parts.filter(Boolean).join(' · ')
}
export function dashboard(state: Snapshot) {
  const history = state.events.filter(e => e.type === 'sample').slice(-60)
  const rows = (e: MonitorEvent) => e.result?.shapeAvailabilities ?? []
  const last = history.at(-1)
  const source = history.findLast(e => rows(e).length > 0)
  const domains = source ? rows(source).map(r => r.faultDomain).sort() : []
  const samples = history.map(e => ({
    event: e, time: clock(e), round: e.round,
    slots: domains.map(name => {
      const row = rows(e).find(r => r.faultDomain === name)
      if (e.result?.outcome === 'ERROR') return { tone: 'error' as const, count: null }
      return {tone: tones[row?.availabilityStatus ?? ''] ?? 'unknown', count: row?.availableCount ?? null}
    }),
  }))
  const logs = state.events.map(e => ({
    key: e.time + e.type + e.round, trace: e.result?.trace, time: clock(e), tone: tones[e.result?.outcome ?? ''] ?? 'neutral',
    text: (e.type === 'sample' ? '第 ' + e.round + ' 轮　' : '') + describe(e) +
      (e.nextIn ? ' · 下轮等待 ' + e.nextIn : ''),
  })).reverse()
  const reason = state.events.at(-1)?.reason
  let alert = ''
  if (reason === 'archive') alert = notices.archive
  else if (reason === 'config') alert = logs[0].text
  else if (last && (last.result?.error || last.result?.outcome === 'SHAPE_NOT_LISTED')) alert = describe(last)
  const known = last && rows(last).length > 0 && last.result?.outcome !== 'ERROR'
  return { domains, samples, logs, alert, known }
}

export function countdown(mode: Snapshot['mode'], deadline: number | undefined, now: number) {
  if (mode === 'creating') return '创建流程'
  if (mode === 'paused') return '已暂停'
  if (mode === 'starting') return '连接中'
  if (mode !== 'running') return '—'
  if (!deadline || now >= deadline) return '查询中'
  const seconds = Math.ceil((deadline - now) / 1000)
  const parts = [Math.floor(seconds / 60) % 60, seconds % 60]
  if (seconds >= 3600) parts.unshift(Math.floor(seconds / 3600))
  return parts.map(n => String(n).padStart(2, '0')).join(':')
}

export function reading(e?: MonitorEvent) {
  if (!e?.result) return { label: e ? describe(e) : '待查询', tone: 'neutral' }
  const { outcome, error } = e.result
  const label = outcome === 'AVAILABLE' ? '有可用资源'
    : outcome === 'OUT_OF_HOST_CAPACITY' ? '暂无资源'
    : error?.kind === 'TIMEOUT' ? '查询超时' : outcomes[outcome] ?? outcome
  return { label, tone: tones[outcome] ?? 'unknown' }
}

export function archiveTitle(file: string) {
  return file.replace(/^watch-(\d{4})(\d\d)(\d\d)-(\d\d)(\d\d)(\d\d)-\d+\.ndjson$/, '$1年$2月$3日  $4:$5:$6')
}
