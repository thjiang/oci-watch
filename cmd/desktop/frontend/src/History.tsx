import { Records, Filters } from './RequestDetails'
import { useEffect, useState } from 'react'
import { monitorName } from './bindings'
import type { Runtime } from './check'
import { archiveTitle, type MonitorEvent } from './monitor'

interface Page {
  partial?: boolean
  total: number
  ready: number
  unavailable: number
  failed: number
  samples: MonitorEvent[]
}

export function History({ runtime }: { runtime: Runtime }) {
  const [files, setFiles] = useState<string[]>([])
  const [selected, select] = useState('')
  const [filterBy, filter] = useState('')
  const [page, setPage] = useState<Page>()
  const [error, setError] = useState('')
  const [refresh, reload] = useState(0)

  useEffect(() => {
    let disposed = false
    async function read() {
      setError('')
      setPage(undefined)
      const names = await runtime.Call.ByName(monitorName + 'Archives') as string[]
      if (disposed) return
      setFiles(names)
      const name = names.includes(selected) ? selected : names[0]
      if (!name) return
      const data = await runtime.Call.ByName(monitorName + 'FilteredHistory', name, filterBy) as Page
      if (!disposed) setPage(data)
    }
    read().catch(() => { if (!disposed) setError('无法读取历史记录，请检查文件或刷新重试。') })
    return () => { disposed = true }
  }, [selected, filterBy, refresh, runtime])

  return <section>
    <div className="row"><h2>历史记录</h2><button onClick={() => reload(n => n + 1)}>刷新</button></div>
    {error && <p className="alert" role="alert">{error}</p>}
    {!files.length && !error && <p className="empty">暂无记录。启动前勾选「保存历史」即可按任务归档。</p>}
    {files.length > 0 && <div className="options">
      <select aria-label="历史文件" value={files.includes(selected) ? selected : files[0]} onChange={e => select(e.target.value)}>
        {files.map(file => <option key={file} value={file}>{archiveTitle(file)} · 东京 · VM.Standard.A1.Flex</option>)}
      </select>
    </div>}
    {page && <>
      {page.partial && <p role="alert">文件末行未写完，已保留完整记录。原文件未修改。</p>}
      <div className="metrics">
        <div>共采样<strong>{page.total} 轮</strong></div>
        <div>有资源<strong>{page.ready} 轮</strong></div>
        <div>暂无资源<strong>{page.unavailable} 轮</strong></div>
        <div>查询失败<strong>{page.failed} 轮</strong></div>
      </div>
      <div className="row"><h2>查询记录</h2><Filters value={filterBy} change={filter}/></div>
      <Records archive events={page.samples.slice().reverse()}/>
      <footer>显示最近 {page.samples.length} 条匹配记录 · 最多 100 条</footer>
    </>}
  </section>
}
