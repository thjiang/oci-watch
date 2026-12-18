import { useState } from 'react'
import type { Runtime } from './check'

export const preferences = 'oci-watch/internal/bridge.Preferences.'

export function Preferences({ api, info, locked }: { api: Runtime, info: string[], locked: boolean }) {
  const [licenses, setLicenses] = useState('')
  const [pending, setPending] = useState(false)
  const [message, setMessage] = useState('')
  const [update, setUpdate] = useState<string[]>([])
  async function invoke(method: string, ...args: boolean[]) {
    setPending(true)
    setMessage('')
    try {
      const result = await api.Call.ByName(preferences + method, ...args)
      if (method === 'Latest') setUpdate(result as string[])
      if (method === 'Import') setMessage(String(result))
    } catch { setMessage('操作失败，请重试') }
    finally { setPending(false) }
  }
  return <section>
    <h3>本地配置</h3>
    <p>选择东京区域的 OCI 配置文件，仅导入 DEFAULT 中的五项配置。私钥保留在原位置，请使用绝对路径。只读监控无需 SSH 公钥。</p>
    <fieldset className="options" disabled={pending || locked}>
      <button onClick={() => invoke('Import', false)}>导入 OCI 配置</button>
      <button onClick={() => invoke('Import', true)}>导入 SSH 公钥</button>
    </fieldset>
    <p role="status">{message}</p>
    <h3>关于 OCI Watch</h3>
    <p>版本 {info[0]} · 构建 {info[1]} · {info[2]}</p>
    <fieldset className="options" disabled={pending}>
      <button onClick={() => invoke('Latest')}>检查更新</button>
      <button onClick={() => invoke('Visit', false)}>访问 GitHub</button>
      <button onClick={() => invoke('Visit', true)}>{update.length > 1 ? '下载更新' : '查看更新日志'}</button>
      {update.length > 1 && <button onClick={() => setUpdate([])}>关闭提示</button>}
    </fieldset>
    <details onToggle={e => {
      if (e.currentTarget.open && !licenses) fetch('./THIRD_PARTY_NOTICES.txt')
        .then(r => r.ok ? r.text() : Promise.reject(r.status))
        .then(setLicenses).catch(() => setLicenses('无法读取第三方许可，请检查安装是否完整。'))
    }}><summary>第三方许可</summary>
      <pre style={{whiteSpace:'pre-wrap',maxHeight:240,overflow:'auto'}}>{licenses}</pre>
    </details>
    <p role="status">{update[0]}</p>
    {update[1] && <div style={{whiteSpace:'pre-wrap',maxHeight:200,overflow:'auto'}}>{update[1]}</div>}
  </section>
}
