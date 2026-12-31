// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import type { Common } from '@afakt/sdk'
import { afterEach, beforeEach, describe, expect, expectTypeOf, it, vi } from 'vitest'
import { apiClient } from './client'
import { ApiError, type ApiErrorKind } from './error'

// Node has no page, so give a relative address the origin that a page would.
class PageRequest extends Request {
  constructor(input: RequestInfo | URL, init?: RequestInit) {
    super(typeof input === 'string' ? new URL(input, 'http://afakt.test') : input, init)
  }
}

type Fetch = (request: Request, init: { signal: AbortSignal; redirect: string }) => Promise<Response>

beforeEach(() => {
  vi.stubGlobal('Request', PageRequest)
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function serve(fetch: Fetch) {
  vi.stubGlobal('fetch', fetch)
  return apiClient()
}

const answer = (status: number, type: string, body: string | null) =>
  serve(() => Promise.resolve(new Response(body, { status, headers: type ? { 'Content-Type': type } : {} })))

const failure = (call: Promise<unknown>) =>
  call.then(
    () => expect.fail('the request did not fail'),
    (error: unknown) => error,
  )

// Calls back once the signal has ended.
function ended(signal: AbortSignal, then: (reason: Error) => void) {
  const end = () => {
    then(signal.reason as Error)
  }
  if (signal.aborted) end()
  else signal.addEventListener('abort', end)
}

// Neither answers in full until the request's signal ends it, as with fetch.
const silent: Fetch = (_, { signal }) =>
  new Promise((_, reject) => {
    ended(signal, reject)
  })
const stalledBody: Fetch = (_, { signal }) => {
  const body = new ReadableStream({
    start: (stream) => {
      ended(signal, (reason) => {
        stream.error(reason)
      })
    },
  })
  return Promise.resolve(new Response(body, { headers: { 'Content-Type': 'application/json' } }))
}

const TEXT = 'text/plain; charset=utf-8'
const HTML = 'text/html; charset=utf-8'
const PROBLEM = 'application/problem+json'
const traceID = 'a'.repeat(32)

type Case = [name: string, status: number, type: string, body: string, kind: ApiErrorKind, code?: string]

// The web listener's refusals, and the text of a server that's about to stop.
const text: Case[] = [
  ['another host', 403, TEXT, "this server doesn't answer for that host\n", 'refused'],
  ['another origin', 403, TEXT, "this server doesn't answer pages of that origin\n", 'refused'],
  ['another page', 403, TEXT, "the API here only answers this server's own page\n", 'refused'],
  ['an unknown path', 404, TEXT, '404 page not found\n', 'not-found'],
  ['another method', 405, TEXT, 'this address only answers GET\n', 'refused'],
  ['a server that stops', 503, TEXT, 'the server is about to stop, so try again shortly\n', 'unavailable'],
]

function problem(status: number, code: string, kind: ApiErrorKind): Case {
  const body: Common.components['schemas']['Error'] = { title: 'Title', status, detail: 'Detail', code, traceID }
  return [code, status, PROBLEM, `${JSON.stringify(body)}\n`, kind, code]
}

const problems = [
  problem(400, 'invalid-request', 'failed'),
  // No route sends a 401 before there's a sign-in.
  problem(401, 'not-signed-in', 'signed-out'),
  problem(403, 'not-allowed', 'refused'),
  problem(404, 'secret-not-found', 'not-found'),
  problem(409, 'profile-exists', 'conflict'),
  problem(412, 'revision-mismatch', 'conflict'),
  problem(429, 'content-writes-busy', 'busy'),
  problem(500, 'internal-error', 'failed'),
  problem(503, 'secret-store-unavailable', 'unavailable'),
  problem(504, 'timeout', 'unavailable'),
]

const others: Case[] = [
  ['a page in place of JSON', 200, HTML, '<!doctype html><title>Sign in to the network</title>', 'failed'],
  ['a proxy error', 502, HTML, '<h1>Bad Gateway</h1>', 'failed'],
  ['cut JSON', 200, 'application/json', '{"workers":[', 'failed'],
  ['nothing', 200, '', '', 'failed'],
  ['a cut problem document', 404, PROBLEM, '{"code":', 'not-found'],
  ['a problem document that is null', 500, PROBLEM, 'null', 'failed'],
]

describe('a failed request', () => {
  it.each([...text, ...problems, ...others])('%s: %i', async (_, status, type, body, kind, code) => {
    const error = await failure(answer(status, type, body).GET('/api/v1/workers'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ kind, code, traceID: code === undefined ? undefined : traceID })
  })

  it('is unreachable when fetch gets no answer, as with a server that is down or a redirect', async () => {
    const client = serve(() => Promise.reject(new TypeError('fetch failed')))

    expect(await failure(client.GET('/api/v1/workers'))).toMatchObject({ kind: 'unreachable' })
  })
})

describe('a write whose reply is lost', () => {
  const cordon = {
    params: { path: { ref: 'worker-a' }, header: { 'If-Match': '"revision"' } },
  }

  it('has an unknown result and is sent once', async () => {
    const fetch = vi.fn(() => Promise.reject(new TypeError('connection lost')))
    const call = serve(fetch).POST('/api/v1/workers/{ref}/cordon', cordon)

    await expect(call).rejects.toBeInstanceOf(ApiError)
    await expect(call).rejects.toMatchObject({ kind: 'unknown-result' })
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('preserves a caller abort during the request', async () => {
    const caller = new AbortController()
    const call = serve(silent).POST('/api/v1/workers/{ref}/cordon', { ...cordon, signal: caller.signal })
    caller.abort()

    await expect(call).rejects.toBe(caller.signal.reason)
  })
})

describe.each([
  ['before the answer', silent],
  ['within the body', stalledBody],
])('a request that ends %s', (_, fetch) => {
  it('is unreachable at its time limit, which is longer than the web listener takes', async () => {
    const limit = new AbortController()
    const timeout = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(limit.signal)

    const call = failure(serve(fetch).GET('/api/v1/workers'))
    limit.abort(new DOMException('too long', 'TimeoutError'))

    expect(await call).toMatchObject({ kind: 'unreachable' })
    expect(timeout.mock.calls[0]?.[0]).toBeGreaterThan(5000)
  })

  it.each(['during', 'before'])('stays an abort when its caller ends it %s the call', async (when) => {
    const caller = new AbortController()
    if (when === 'before') caller.abort()

    const call = failure(serve(fetch).GET('/api/v1/workers', { signal: caller.signal }))
    caller.abort()

    const error = await call
    expect(error).toMatchObject({ name: 'AbortError' })
    expect(error).not.toBeInstanceOf(ApiError)
  })
})

describe('a good answer', () => {
  it('has the data, from a relative address, with redirects refused', async () => {
    const sent: [string, string][] = []
    const client = serve((request, init) => {
      sent.push([request.url, init.redirect])
      return Promise.resolve(Response.json({ workers: [] }))
    })

    const { data } = await client.GET('/api/v1/workers')

    expect(data).toEqual({ workers: [] })
    expect(sent).toEqual([['http://afakt.test/api/v1/workers', 'error']])
  })

  it('can be empty', async () => {
    const { response } = await answer(204, '', null).GET('/api/v1/workers')

    expect(response.status).toBe(204)
  })
})

// V1: //web:tsc_test refuses these lines once the types accept a field that the contract doesn't have, such as
// when they're `any`.
it('types an answer with the fields of the contract and no other', async () => {
  const { data } = await answer(200, 'application/json', '{"workers":[]}').GET('/api/v1/workers')
  type Worker = NonNullable<typeof data>['workers'][number]

  expect(data?.workers).toEqual([])
  expectTypeOf<Worker>().toHaveProperty('name')
  expectTypeOf<Worker>().not.toHaveProperty('nope')
  expectTypeOf<Common.components['schemas']['Error']>().not.toHaveProperty('nope')
})
