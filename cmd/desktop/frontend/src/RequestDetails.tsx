import { useState } from 'react'
import { clock, describe, elapsed, reading, requestDetails, type MonitorEvent } from './monitor'

export function Filters({ value, change }: { value: string, change: (v: string) => void }) {
  return <nav aria-label="筛选查询结果">{[['','全部'],['ERROR','异常'],['AVAILABLE','可用']].map(([key,label]) =>
    <button key={key} aria-pressed={value === key} onClick={() => change(key)}>{label}</button>)}</nav>
}

export function Partitions({ event }: { event: MonitorEvent }) {
  return <div className="partitions">{event.result?.shapeAvailabilities?.map(row =>
    <div key={row.faultDomain}><code>{row.faultDomain.replace(/^FAULT-DOMAIN-/, '分区 ')}</code>
      <span>{reading({...event, result:{outcome:row.availabilityStatus}}).label}</span>
      <span>可用数量 {row.availableCount ?? '—'}</span>
      <code>{row.faultDomain} · {row.availabilityStatus}</code></div>)}</div>
}

function RequestDetails({ event }: { event: MonitorEvent }) {
  const [copy, setCopy] = useState('复制诊断信息')
  const trace = event.result?.trace
  const requests = trace?.requests ?? []
  async function copyDetails() {
    try {
      await navigator.clipboard.writeText([event.time, describe(event), ...requestDetails(trace)].join('\n'))
      setCopy('已复制')
    } catch { setCopy('复制失败，请手动选取') }
  }
  return <section className="inspector">
    <div className="row"><b>请求明细 · {requests.length} 次</b>
      <button className="link" onClick={copyDetails}>{copy}</button></div>
    <p>{describe(event)}</p>
    {requests.map((r,i) => <div className="request" key={i}>
      <code>{r.operation}</code><span>第 {r.attempt} 次</span><code>{elapsed(r.durationMs)}</code>
      <span>{r.route}</span><span>{r.stage}</span>
      <span className={r.outcome === 'OK' ? 'free' : 'error'}>{r.outcome === 'OK' ? '成功' : r.outcome} {r.reason}</span>
    </div>)}
    <Partitions event={event}/>
  </section>
}

export function Records({ events, archive = false }: { events: MonitorEvent[], archive?: boolean }) {
  return <div className={'records' + (archive ? ' archive' : '')}>
    <div className="columns"><span>时间</span><span>轮次</span><span>查询结果</span><span>耗时</span><span>重试</span>{!archive && <span>下轮等待</span>}</div>
    {!events.length && <p className="empty">暂无匹配记录</p>}
    {events.map(e => {
      const key = e.time + e.type + e.round
      const trace = e.result?.trace
      const { tone, label } = reading(e)
      const time = new Date(e.time)
      if (!e.result) return <div key={key} className="notice"><time>{clock(e)}</time>{label}</div>
      return <details key={key} data-round={e.type === "sample" ? e.round : undefined}>
        <summary className="columns" title={time.toLocaleString()}>
          <time>{archive && time.toLocaleDateString() + ' '}{clock(e)}</time>
          <code>#{String(e.round).padStart(3,'0')}</code>
          <span className={tone}>{label}</span>
          <code>{trace ? elapsed(trace.durationMs) : '—'}</code>
          <code>{trace?.requests?.filter(r => r.attempt > 1).length ?? '—'}</code>
          {!archive && <code>{e.nextIn ?? '—'}</code>}
        </summary>
        <RequestDetails event={e}/>
      </details>
    })}
  </div>
}
