import { probe, sampleEvent } from './bindings.ts'

export interface Runtime {
  Call: { ByName: (name: string, ...args: (string | number | boolean)[]) => Promise<unknown> }
  Events: { On: (name: string, fn: (event: {data: unknown}) => void) => () => void }
}

export function check(runtime: Runtime, n: number, report: (status: string) => void) {
  let active = true
  let received = false
  let replied = false
  const off = runtime.Events.On(sampleEvent, event => {
    if (!active || event.data !== n) return
    received = true
    update()
  })
  const timer = setTimeout(() => finish('通信超时，请重试'), 5000)
  function cancel() {
    if (!active) return
    active = false
    clearTimeout(timer)
    off()
  }
  function finish(status: string) {
    if (!active) return
    cancel()
    report(status)
  }
  function update() {
    if (!active) return
    if (received && replied) finish('双向通信正常 · 已取消订阅')
    else report(received ? '已收到事件，等待 Go 返回' : 'Go 已返回，等待事件')
  }
  try {
    probe(runtime.Call.ByName, n).then(value => {
      if (value !== n) return finish('Go 返回的序号不匹配')
      replied = true
      update()
    }).catch(() => finish('Go 调用失败，请重试'))
  } catch {
    finish('无法调用 Go 服务')
  }
  return cancel
}
