// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { afterEach, expect, test, vi } from 'vitest'
import type { Common, System, Workflows } from './index.js'
import { createClient, RequestError, ResponseError } from './index.js'

const baseUrl = 'https://afakt.example'
const healthPath = '/api/v1/system/health'
const versionPath = '/api/v1/system/version'

afterEach(() => vi.restoreAllMocks())

test('lists workflows and decodes the empty collection', async () => {
  const list = { workflows: [] } satisfies Workflows.components['schemas']['WorkflowList']
  const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValueOnce(Response.json(list))
  const server = createClient({ baseUrl, fetch })

  const { data } = await server.GET('/api/v1/workflows')

  expect(data).toEqual(list)
  expect(fetch.mock.calls[0]?.[0]).toMatchObject({ method: 'GET', url: `${baseUrl}/api/v1/workflows` })
})

test('reads health and version through the same client and sends per-call headers', async () => {
  const health = { status: 'Ok' } satisfies System.components['schemas']['Health']
  const version = { version: 'v0.1.0' } satisfies System.components['schemas']['Version']
  const fetch = vi
    .fn<typeof globalThis.fetch>()
    .mockResolvedValueOnce(Response.json(health))
    .mockResolvedValueOnce(Response.json(version))
  const server = createClient({ baseUrl: `${baseUrl}/`, fetch })

  const checks = await server.GET(healthPath, { headers: { 'X-Request-ID': 'check-1' } })
  const build = await server.GET(versionPath)

  expect(checks.data).toEqual(health)
  expect(build.data).toEqual(version)
  const request = fetch.mock.calls[0]?.[0]
  expect(request).toBeInstanceOf(Request)
  if (request instanceof Request) {
    expect(request.url).toBe(baseUrl + healthPath)
    expect(request.headers.get('x-request-id')).toBe('check-1')
  }
  expect(fetch.mock.calls[0]?.[1]?.redirect).toBe('error')
})

test('repeats a read once when the response body is lost', async () => {
  const lost = new ReadableStream({
    start(body) {
      body.error(new Error('Connection lost'))
    },
  })
  const fetch = vi
    .fn<typeof globalThis.fetch>()
    .mockResolvedValueOnce(new Response(lost))
    .mockResolvedValueOnce(Response.json({ status: 'Failing' }))
  const server = createClient({ baseUrl, fetch })

  const { data } = await server.GET(healthPath)

  expect(data?.status).toBe('Failing')
  expect(fetch).toHaveBeenCalledTimes(2)
  expect(fetch.mock.calls[0]?.[1]?.signal).toBe(fetch.mock.calls[1]?.[1]?.signal)
})

test('gives up when the second attempt at a read also loses its answer', async () => {
  const fetch = vi.fn<typeof globalThis.fetch>().mockRejectedValue(new TypeError('Connection lost'))
  const server = createClient({ baseUrl, fetch })

  await expect(server.GET(healthPath)).rejects.toMatchObject({ kind: 'unreachable' })
  expect(fetch).toHaveBeenCalledTimes(2)
})

test('retries HEAD and accepts its successful response without a body', async () => {
  const response = new Response(null, { status: 200 })
  const fetch = vi
    .fn<typeof globalThis.fetch>()
    .mockRejectedValueOnce(new TypeError('Connection lost'))
    .mockResolvedValueOnce(response)
  const server = createClient({ baseUrl, fetch })

  // The current contract has no HEAD operation, so exercise the transport at runtime.
  const read: unknown = Reflect.apply(server.HEAD, server, [healthPath])

  await expect(read).resolves.toEqual({ data: undefined, response })
  expect(fetch).toHaveBeenCalledTimes(2)
  expect(fetch.mock.calls[0]?.[0]).toMatchObject({ method: 'HEAD' })
})

test('accepts a 204 response without a body', async () => {
  const response = new Response(null, { status: 204 })
  const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValueOnce(response)
  const server = createClient({ baseUrl, fetch })

  await expect(server.GET(healthPath)).resolves.toEqual({ data: undefined, response })
})

test('reports an unknown outcome and sends a write only once when its answer is lost', async () => {
  const fetch = vi.fn<typeof globalThis.fetch>().mockRejectedValue(new TypeError('Connection lost'))
  const server = createClient({ baseUrl, fetch })

  const write = server.POST('/api/v1/workers/{ref}/cordon', {
    params: { path: { ref: 'worker-a' }, header: { 'If-Match': '"revision"' } },
  })

  await expect(write).rejects.toBeInstanceOf(RequestError)
  await expect(write).rejects.toMatchObject({
    kind: 'unknown-result',
    message: 'The result of the request is unknown.',
  })
  expect(fetch).toHaveBeenCalledTimes(1)
})

test('keeps a problem body and its extensions without repeating a completed HTTP response', async () => {
  const problem = {
    status: 429,
    title: 'Too Many Requests',
    detail: 'Wait before trying again.',
    code: 'TooManyRequests',
    traceID: '1234567890abcdef1234567890abcdef',
  } satisfies Common.components['schemas']['Error']
  const body = { ...problem, extension: 'operation detail' }
  const headers = { 'Content-Type': 'Application/Problem+JSON; charset=utf-8', 'Retry-After': '15' }
  const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValue(Response.json(body, { status: 429, headers }))
  const server = createClient({ baseUrl, fetch })

  const read = server.GET(healthPath)

  await expect(read).rejects.toBeInstanceOf(ResponseError)
  await expect(read).rejects.toMatchObject({ status: 429, problem: body, headers: new Headers(headers) })
  expect(fetch).toHaveBeenCalledTimes(1)
})

test.each([
  ['broken problem document', 'application/problem+json', '{', 503],
  ['missing problem body', 'application/problem+json', null, 503],
  ['non-problem HTTP failure', 'text/plain', 'bad gateway', 502],
  ['non-JSON success', 'text/html', '<p>Proxy</p>', 200],
  ['broken JSON success', 'application/json', '{', 200],
])('reports the HTTP status for a %s', async (_name, mediaType, body, status) => {
  const fetch = vi
    .fn<typeof globalThis.fetch>()
    .mockResolvedValue(new Response(body, { status, headers: { 'Content-Type': mediaType } }))
  const server = createClient({ baseUrl, fetch })

  await expect(server.GET(versionPath)).rejects.toMatchObject({ status, problem: undefined })
  expect(fetch).toHaveBeenCalledTimes(1)
})

test('includes the time spent reading the body in the deadline', async () => {
  const deadline = new AbortController()
  const timeout = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(deadline.signal)
  const fetch = vi.fn<typeof globalThis.fetch>().mockImplementation((_request, options) => {
    const body = new ReadableStream({
      start(stream) {
        options?.signal?.addEventListener(
          'abort',
          () => {
            stream.error(new Error('Timed out'))
          },
          { once: true },
        )
      },
    })
    deadline.abort()
    return Promise.resolve(new Response(body))
  })
  const server = createClient({ baseUrl, fetch })

  await expect(server.GET(healthPath)).rejects.toMatchObject({ kind: 'unreachable' })
  expect(timeout).toHaveBeenCalledWith(10_000)
  expect(fetch).toHaveBeenCalledTimes(1)
})

test('leaves a caller cancellation on a read intact and skips a request already cancelled', async () => {
  const controller = new AbortController()
  const fetch = vi.fn<typeof globalThis.fetch>().mockImplementation(() => {
    controller.abort()
    return Promise.reject(new TypeError('Connection lost'))
  })
  const server = createClient({ baseUrl, fetch })

  await expect(server.GET(versionPath, { signal: controller.signal })).rejects.toMatchObject({ name: 'AbortError' })
  await expect(server.GET(versionPath, { signal: controller.signal })).rejects.toMatchObject({ name: 'AbortError' })
  expect(fetch).toHaveBeenCalledTimes(1)
})
