import test from 'node:test'
import assert from 'node:assert/strict'
import { initial, newer, dashboard, describe, requestDetails } from './src/monitor.ts'

const sample = { type: 'sample', round: 1, time: '2026-01-01T00:00:00Z', result: {
  outcome: 'AVAILABLE', shapeAvailabilities: [
    { faultDomain: 'B', availabilityStatus: 'AVAILABLE', availableCount: null },
    { faultDomain: 'A', availabilityStatus: 'OUT_OF_HOST_CAPACITY', availableCount: 0 },
  ],
}, newlyAvailable: ['B'] }

test('real domains stay aligned by name, missing counts differ from zero', () => {
  const second = structuredClone(sample)
  second.result.shapeAvailabilities.reverse()
  const data = dashboard({events:[sample,second]})
  assert.deepEqual(data.domains, ['A','B'])
  assert.deepEqual(data.samples[0].slots, [{tone:'full',count:0},{tone:'free',count:null}])
  assert.deepEqual(data.samples[1].slots,data.samples[0].slots)
  assert.match(data.logs[0].text,/新增可用 B/)
})

test('failure hides previous availability even after stopping', () => {
  const failure = { ...sample, result:{outcome:'ERROR',error:{kind:'TIMEOUT'}}, nextIn:'2m5s' }
  const data = dashboard({events:[sample,failure,{type:'stopped',time:sample.time,reason:'failure_limit'}]})
  assert.equal(data.known,false)
  assert.match(data.alert,/TIMEOUT/)
  assert.match(data.logs[1].text,/2m5s/)
  assert.ok(data.samples[1].slots.every(s => s.tone==='error' && s.count===null))
})

test('config errors do not fabricate samples', () => {
  const data = dashboard({events:[{type:'stopped',reason:'config',time:sample.time,result:{outcome:'ERROR',error:{kind:'CONFIG'}}}]})
  assert.match(data.alert,/CONFIG/)
  assert.equal(data.samples.length,0)
})

test('late snapshots cannot overwrite newer revisions', () => {
  const current = { ...initial, revision:10, mode:'paused' }
  assert.equal(newer(current,initial),current)
  assert.equal(newer(initial,current),current)
})

import { countdown } from './src/monitor.ts'
test('countdown follows the engine deadline, including delayed events and backoff', () => {
  assert.equal(countdown('running', 60000, 100), '01:00')
  assert.equal(countdown('running', 145000, 5000), '02:20')
  assert.equal(countdown('running', 3601000, 0), '01:00:01')
  assert.equal(countdown('running', 60000, 61000), '查询中')
  assert.equal(countdown('running', undefined, 0), '查询中')
  assert.equal(countdown('paused', 60000, 0), '已暂停')
  assert.equal(countdown('stopped', 60000, 0), '—')
})

test('timeout summary, individual requests, recovery and legacy archives', () => {
  const error = { kind: 'TIMEOUT', operation: 'ListFaultDomains' }
  const result = { outcome: 'ERROR', error }
  assert.equal(describe({ result }), 'TIMEOUT · ListFaultDomains')
  const call = { ...error, attempt: 3, durationMs: 12001, stage: '等待响应', route: '环境直连', outcome: 'TIMEOUT', reason: '请求超时' }
  const trace = { durationMs: 39214, requests: [call] }
  assert.match(describe({result:{ ...result, trace }}), /请求超时 · 等待响应 · 尝试 3 次 · 环境直连 · 耗时 39.21 s/)
  assert.match(requestDetails(trace)[0], /ListFaultDomains · 第 3 次 · 12.00 s/)
  trace.requests.push({ ...call, outcome: 'OK', reason: undefined })
  assert.match(describe({result:{ outcome:'AVAILABLE', trace }}), /有容量 · 发生重试/)
})

import { reading, archiveTitle } from './src/monitor.ts'
test('timeline keeps the newest 60 queries, including a timeout after availability', () => {
  const events = Array.from({length:61}, (_,i) => ({...sample, round:i+1}))
  events.push({...sample, round:62, result:{outcome:'ERROR',error:{kind:'TIMEOUT'}}})
  const {samples} = dashboard({events})
  assert.equal(samples.length,60)
  assert.equal(samples[0].round,3)
  assert.equal(reading(samples.at(-2).event).label,'有可用资源')
  assert.deepEqual(reading(samples.at(-1).event),{tone:'error',label:'查询超时'})
  assert.equal(reading({result:{outcome:'UNKNOWN'}}).label,'容量未知')
  assert.equal(reading({result:{outcome:'OUT_OF_HOST_CAPACITY'}}).label,'暂无资源')
})
test('archive labels use the local creation timestamp', () => {
  assert.equal(archiveTitle('watch-20261218-123621-3076682160.ndjson'),'2026年12月18日  12:36:21')
})
