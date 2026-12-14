// Uji api.ts tanpa browser (termasuk iPhone lama): node --experimental-transform-types e2e/uji-api.mjs
import assert from 'node:assert/strict'
import { api, apiUlang, ApiError, detikTunggu } from '../src/api.ts'

// iOS < 17.4 tidak punya AbortSignal.any (dan < 16.4 tidak punya .timeout)
delete AbortSignal.any
delete AbortSignal.timeout

const jawab = (status, body = {}, headers = {}) => new Response(JSON.stringify(body), { status, headers })
let berikut
globalThis.fetch = (_u, { signal }) =>
  new Promise((ok, tolak) => {
    signal.addEventListener('abort', () => tolak(new DOMException('aborted', 'AbortError')))
    if (berikut) ok(berikut())
  })
const gagal = async (p) => p.then(() => assert.fail('seharusnya gagal'), (e) => e)

berikut = () => jawab(200, { a: 1 })
assert.deepEqual(await api('/x', 'GET', undefined, { timeoutMs: 1000 }), { a: 1 })

berikut = undefined // server tidak menjawab
assert.equal((await gagal(api('/x', 'GET', undefined, { timeoutMs: 20 }))).name, 'TimeoutError')
const c = new AbortController()
const p = gagal(api('/x', 'GET', undefined, { signal: c.signal }))
c.abort()
assert.equal((await p).name, 'AbortError')

berikut = () => jawab(503, { error: 'penuh' }, { 'Retry-After': '3' })
let e = await gagal(api('/x'))
assert.ok(e instanceof ApiError && e.status === 503 && e.retryAfter === 3)
berikut = () => jawab(429, { error: 'x', retry_after: 12 })
assert.equal((await gagal(api('/x'))).retryAfter, 12)

assert.equal(detikTunggu(new ApiError(503, '', 0)), 1)
assert.equal(detikTunggu(new ApiError(503, '', 4)), 4)
assert.equal(detikTunggu(new ApiError(401, '')), 0)
assert.equal(detikTunggu(new ApiError(409, '')), 0)
assert.equal(detikTunggu(new DOMException('', 'TimeoutError')), 3)
assert.equal(detikTunggu(new TypeError('jaringan putus')), 0)

// apiUlang: jeda dipercepat supaya uji cepat
globalThis.setTimeout = (f) => (f(), 0)
let n = 0
const catatan = []
assert.equal(await apiUlang(async () => { if (++n < 3) throw new ApiError(503, '', 2); return 'ok' }, (x) => catatan.push(x)), 'ok')
assert.deepEqual(catatan, [1, 2, 0])
n = 0
e = await gagal(apiUlang(async () => { n++; throw new ApiError(503, '', 1) }, undefined, 4))
assert.equal(n, 4) // berhenti sesudah batas
n = 0
await gagal(apiUlang(async () => { n++; throw new ApiError(401, '') }))
assert.equal(n, 1) // 401 tidak diulang

console.log('uji api: lulus')
