import { Preferences, preferences } from './Preferences'
import { Filters, Records, Partitions } from './RequestDetails'
import { countdown, dashboard, reading, initial, newer, type Snapshot } from './monitor'
import { monitorEvent, monitorName } from './bindings'
import { useEffect, useState, useReducer } from 'react'
import { check, type Runtime } from './check'
import { createRoot } from 'react-dom/client'
import { History } from './History'
import './style.css'

document.documentElement.lang = 'zh-CN'

const icons = {
  network: 'M3 9a13 13 0 0 1 18 0M6 13a9 9 0 0 1 12 0M9 17a5 5 0 0 1 6 0M12 20h.1',
  settings: 'M4 6h5m4 0h7M4 12h9m4 0h3M4 18h5m4 0h7M9 4v4h4V4zM13 10v4h4v-4zM9 16v4h4v-4z',
  pause: 'M8 5v14M16 5v14',
  stop: 'M5 5h14v14H5z',
  bolt: 'M14 2 4 14h7l-1 8 10-12h-7z',
}
function Icon({ name }: { name: keyof typeof icons }) {
  return <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d={icons[name]}/></svg>
}

function Connection() {
  const [round, setRound] = useState(1)
  const [status, setStatus] = useState('正在连接 Go 服务…')
  useEffect(() => {
    let disposed = false
    let cancel: (() => void) | undefined
    setStatus('正在连接 Go 服务…')
    const url = '/wails/runtime.js'
    import(/* webpackIgnore: true */ url).then((runtime: Runtime) => {
      if (!disposed) cancel = check(runtime, round, setStatus)
    }).catch(() => {
      if (!disposed) setStatus('无法加载 Wails 通信接口')
    })
    return () => {
      disposed = true
      cancel?.()
    }
  }, [round])
  return <details>
    <summary><Icon name="network"/>通信诊断</summary>
    <div className="diagnostic">
      <span role="status">#{round}　{status}</span>
      <button onClick={() => setRound(n => n + 1)}>重新测试</button>
    </div>
  </details>
}


const modes = { creating: '创建流程中', idle: '未开始', starting: '连接中', running: '监控中', paused: '已暂停', stopped: '已停止' }
function Countdown({ state }: { state: Snapshot }) {
  const deadline = state.events.at(-1)?.nextAt
  const [, tick] = useReducer(n => n + 1, 0)
  useEffect(() => {
    if (!deadline || state.mode !== 'running') return
    const timer = setInterval(() => {
      tick()
      if (Date.now() >= deadline) clearInterval(timer)
    }, 250)
    return () => clearInterval(timer)
  }, [deadline, state.mode])
  return <div>下轮查询<strong className="blue" role="timer">{countdown(state.mode, deadline, Date.now())}</strong></div>
}

function App() {
  const [state, update] = useReducer(newer, initial)
  const [connection, retry] = useReducer(n => n + 1, 0)
  const [runtime, setRuntime] = useState<Runtime>()
  const [failure, setFailure] = useState('')
  const [busy, setBusy] = useState(false)
  const [seconds, setSeconds] = useState('60')
  const [proxyMode, setProxyMode] = useState('env')
  const [address, setAddress] = useState('http://127.0.0.1:7897')
  const [auto, setAuto] = useState(false)
  const [accepted, setAccepted] = useState(false)
  const [save, setSave] = useState(false)
  const [history, showHistory] = useState(false)
  const { mode, interval } = state
  const [info, setInfo] = useState<string[]>([])
  const [settings, setSettings] = useState(false)
  const [filter, setFilter] = useState('')
  const { samples, alert } = dashboard(state)
  const latest = samples.at(-1)
  const active = mode === 'running' || mode === 'paused'
  const locked = active || mode === 'starting' || mode === 'creating'
  const automatic = locked ? state.auto : auto
  const result = state.placement
  const current = reading(latest?.event)
  const records = state.events.filter(e => !filter || e.result?.outcome === filter).reverse()
  const timeout = latest?.event.result?.error?.kind === 'TIMEOUT'
  const proxyLabel = proxyMode === 'env' ? '继承环境' : proxyMode === 'direct' ? '直连' : '自定义代理'

  useEffect(() => {
    let disposed = false
    let off: (() => void) | undefined
    const url = '/wails/runtime.js'
    const bridge = import(/* webpackIgnore: true */ url)
    bridge.then(async (api: Runtime) => {
      if (disposed) return
      off = api.Events.On(monitorEvent, e => update(e.data as Snapshot))
      const snapshot = await api.Call.ByName(monitorName + 'Snapshot') as Snapshot
      if (!disposed) {
        update(snapshot)
        setSeconds(String(snapshot.interval))
        setSave(snapshot.archive)
        const custom = !['env', 'direct'].includes(snapshot.proxy)
        setProxyMode(custom ? 'custom' : snapshot.proxy)
        if (custom) setAddress(snapshot.proxy)
        setRuntime(api)
        const details = await api.Call.ByName(preferences + 'Info') as string[]
        if (!disposed) {
          setInfo(details)
          if (details[3] === 'false') setSettings(true)
        }
      }
    }).catch(() => { if (!disposed) setFailure('无法读取监控状态') })
    const refresh = () => {
      if (disposed || !off) return
      bridge.then(async (api: Runtime) => {
        const snapshot = await api.Call.ByName(monitorName + 'Snapshot') as Snapshot
        if (!disposed) update(snapshot)
      }).catch(() => { if (!disposed) setFailure('无法同步监控状态，请重新连接') })
    }
    window.addEventListener('focus', refresh)
    return () => { disposed = true; off?.(); window.removeEventListener('focus', refresh) }
  }, [connection])
  async function command(action: 'start' | 'pause' | 'resume' | 'stop') {
    if (!runtime || busy) return
    setFailure('')
    setBusy(true)
    try {
      if (action === 'start') {
        const value = Number(seconds)
        if (!Number.isInteger(value) || value < 1 || value > 86400) {
          setFailure('查询间隔请输入 1 到 86400 之间的整数秒')
          return
        }
        const proxy = proxyMode === 'custom' ? address.trim() : proxyMode
        if (proxyMode === 'custom' && !/^(https?|socks5h?):\/\/[^@/?#\s]+:\d+$/.test(proxy)) {
          setFailure('请填写代理地址和端口，例如 http://127.0.0.1:7897')
          return
        }
        if (auto) {
          if (!accepted) return
          await runtime.Call.ByName(monitorName + 'StartOctober', value, proxy, save, accepted)
          setAccepted(false)
          setAuto(false)
        } else {
          await runtime.Call.ByName(monitorName + 'Start', value, proxy, save)
        }
        showHistory(false)
        setSettings(false)
        setFilter('')
      } else {
        await runtime.Call.ByName(monitorName + 'Command', action)
      }
    } catch {
      setFailure(action === 'start' ? '启动失败，请检查代理、配置目录写入权限和任务状态' : '操作未确认，请核对当前状态')
    } finally {
      try {
        update(await runtime.Call.ByName(monitorName + 'Snapshot') as Snapshot)
      } catch { setFailure('读取监控状态失败') }
      setBusy(false)
    }
  }

  return <main>
    <header>
      <div className="brand"><svg width="27" height="26" viewBox="0 0 30 26" aria-hidden="true">
        <path d="M1 14h7l4-12 6 22 4-10h7" stroke="currentColor" strokeWidth="2.3" fill="none" strokeLinejoin="round"/>
      </svg>OCI Watch</div>
      <nav aria-label="页面">
        <button aria-pressed={!history} onClick={() => showHistory(false)}>实时监控</button>
        <button disabled={!runtime} aria-pressed={history} onClick={() => {showHistory(true); setSettings(false)}}>历史记录</button>
      </nav>
      <div className="tools"><Connection/>
        <button className="plain" aria-expanded={settings} onClick={() => {showHistory(false); setSettings(!settings)}}><Icon name="settings"/>设置</button>
      </div>
    </header>
    {state.warning && <p role="alert">{state.warning}</p>}
    {failure && <p role="alert">{failure} {(!runtime || failure.includes('状态')) && <button disabled={busy} onClick={() => { setFailure(''); setRuntime(undefined); setAccepted(false); retry() }}>重新连接</button>}</p>}
    {history && runtime ? <History runtime={runtime}/> : <>
    <section className="toolbar">
      <div>
        <h1>东京 <small>ap-tokyo-1 · AD-1</small></h1>
        <p>VM.Standard.A1.Flex　 /　 2 OCPUs　 /　 12 GB</p>
      </div>
      <div className="controls">
        <span className={mode}>{modes[mode]}</span>
        <button className="primary" disabled={!runtime || busy || (locked && !active) || (!locked && auto && !accepted)}
          onClick={() => command(mode === 'running' ? 'pause' : mode === 'paused' ? 'resume' : 'start')}>
          {mode === 'running' ? <><Icon name="pause"/>暂停</> : mode === 'paused' ? '恢复' : mode === 'starting' ? '预检中' : mode === 'creating' ? '处理中' : auto ? '启动自动创建' : '开始监控'}
        </button>
        <button disabled={!runtime || busy || !locked} onClick={() => command('stop')}><Icon name="stop"/>停止</button>
      </div>
    </section>
    <div className="row mode">
      <span>{automatic ? <><Icon name="bolt"/>自动创建 October</> : '只读监控'}{automatic && locked && result?.stage === 'armed' && ' · 预检通过，等待容量'}</span>
      <button className="link" aria-expanded={settings} onClick={() => setSettings(!settings)}>{settings ? '收起配置' : '查看配置 ›'}</button>
    </div>
    {settings && <div className="settings">
      <fieldset className="options" disabled={!runtime || busy || locked}>
        <label>间隔 <input type="number" min="1" max="86400" value={seconds} onChange={e => setSeconds(e.target.value)} /> 秒</label>
        <label>代理 <select value={proxyMode} onChange={e => setProxyMode(e.target.value)}>
          <option value="env">继承环境</option><option value="direct">直连</option><option value="custom">Clash / 自定义</option>
        </select></label>
        {proxyMode === 'custom' && <input aria-label="代理地址" value={address} onChange={e => setAddress(e.target.value)} />}
        <label><input type="checkbox" checked={save} onChange={e => setSave(e.target.checked)} />保存历史</label>
        <label><input type="checkbox" checked={!!automatic} onChange={e => {
          setAuto(e.target.checked)
          setAccepted(false)
        }} />自动创建 October</label>
      </fieldset>
    {runtime && <Preferences api={runtime} info={info} locked={busy || locked || accepted} />}
    <small>macOS 关闭窗口后仍在后台运行，可从菜单栏 OCI 退出。启动任务时保存设置，运行中的只读监控将在下次启动时继续。</small>
    </div>}
    {automatic && (!locked || settings || mode === 'creating') && <section className="launch">
      <h2>有容量时自动创建一台 October</h2>
      <p>东京 AD-1 · 根区间 · Ubuntu 26.04 ARM64 · 2 OCPUs / 12 GB · 200 GB 引导卷 · 120 VPUs/GB</p>
      <p>公网 IPv4 与 IPv6 自动分配 · 使用文件内全部 Ed25519 公钥 · 选择唯一匹配的双栈子网或 OCI_WATCH_SUBNET_ID 指定的子网</p>
      {!locked && <label><input type="checkbox" checked={accepted} disabled={busy}
        onChange={e => setAccepted(e.target.checked)} />我已核对账户、网络和费用，授权本次任务自动提交上述配置。可能产生费用，不保证免费。</label>}
      {mode === 'creating' && <p>停止只能取消本地等待，无法撤回已发往 OCI 的请求。</p>}
    </section>}
    {result && (settings || !locked || result.stage !== 'armed') && <section role="status" className="placement">
      <b className={result.stage === 'created' ? 'free' : 'unknown'}>{locked ? 'October' : '上次任务'}</b>
      <span>{result.message}</span>
      {result.ipv4 && <code>IPv4　{result.ipv4}</code>}
      {result.ipv6 && <code>IPv6　{result.ipv6}</code>}
    </section>}
    <section className="metrics" aria-label="最近采样">
      <div>当前容量<strong className={current.tone === 'error' ? '' : current.tone}>{current.tone === 'error' ? '容量未知' : current.label}</strong></div>
      <Countdown state={state}/>
      <div>最近查询<strong>{latest?.time ?? '—'}</strong></div>
      <div>已采样<strong>{latest?.round ?? 0} 轮</strong></div>
    </section>
    <section className="timeline">
      <div className="strip">{Array.from({length:60}, (_,i) => {
        const sample = samples[i + samples.length - 60]
        if (!sample) return <i key={i}/>
        const {tone,label} = reading(sample.event)
        const title = '#' + sample.round + ' · ' + sample.time + ' · ' + label
        return <button key={i} title={title} aria-label={title} className={tone} onClick={() => {
          setFilter('')
          requestAnimationFrame(() => {
            const item = document.querySelector<HTMLDetailsElement>('details[data-round="' + sample.round + '"]')
            if (item) {item.open = true; item.scrollIntoView({block:'center'}); item.querySelector('summary')?.focus({preventScroll:true})}
          })
        }}/>
      })}</div>
      <div className="caption">最近 60 轮 · 最新在右
        <span className="legend"><span className="free">有资源</span><span className="full">暂无资源</span><span className="error">失败</span><span className="unknown">未知或不支持</span></span>
      </div>
      {latest?.event.result?.shapeAvailabilities?.length ? <details className="partition">
        <summary>分区详情</summary><Partitions event={latest.event}/>
      </details> : null}
      {alert && <p role="alert">{timeout && state.events.at(-1)?.reason !== 'archive' && state.events.at(-1)?.reason !== 'config'
        ? '上轮查询超时' + (mode === 'running' ? '，监控仍在继续' : '') : alert}</p>}
    </section>
    <div className="row"><h2>运行日志</h2><Filters value={filter} change={setFilter}/></div>
    <Records events={records}/>
    <footer>{proxyLabel} · 间隔 {locked ? interval : seconds} s · {save ? '已开启历史记录' : '未保存历史'} · 关闭窗口后仍在后台运行</footer>
    </>}
  </main>
}

createRoot(document.getElementById('root')!).render(<App />)
