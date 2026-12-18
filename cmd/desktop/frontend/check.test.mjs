import test from 'node:test'
import assert from 'node:assert/strict'
import { check } from './src/check.ts'

function setup() {
  const reply = Promise.withResolvers()
  const state = { off: 0, reports: [] }
  state.cancel = check({
    Events: { On(name, fn) {
      assert.equal(name, 'oci-watch:demo-sample')
      state.send = data => fn({ data })
      return () => state.off++
    } },
    Call: { ByName(name, n) {
      assert.equal(name, 'oci-watch/internal/bridge.Service.Probe')
      assert.equal(n, 7)
      return reply.promise
    } },
  }, 7, status => state.reports.push(status))
  return { state, reply }
}

for (const first of ['event', 'reply']) {
  test(first + ' first', async () => {
    const {state, reply} = setup()
    state.send(6)
    assert.equal(state.reports.length, 0)
    if (first === 'event') state.send(7)
    reply.resolve(7)
    await reply.promise
    if (first === 'reply') state.send(7)
    assert.match(state.reports.at(-1), /双向通信正常/)
    state.cancel()
    assert.equal(state.off, 1)
  })
}

test('ignore late results after cleanup', async () => {
  const {state, reply} = setup()
  state.cancel()
  state.send(7)
  reply.resolve(7)
  await reply.promise
  assert.equal(state.off, 1)
  assert.deepEqual(state.reports, [])
})

test('timeout releases listener', t => {
  t.mock.timers.enable({apis: ['setTimeout']})
  const { state } = setup()
  t.mock.timers.tick(5000)
  assert.equal(state.off, 1)
  assert.match(state.reports.at(-1), /超时/)
})
