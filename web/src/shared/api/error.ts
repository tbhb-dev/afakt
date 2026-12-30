// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import type { components } from './schema'

type Problem = components['schemas']['Error']

/** What a failed request means to a screen, which chooses its words by it. */
export type ApiErrorKind =
  | 'unreachable' // No answer came, or none within the time limit.
  | 'signed-out'
  | 'refused'
  | 'not-found'
  | 'conflict' // What the screen shows is out of date.
  | 'busy' // Too many requests.
  | 'unavailable' // The server can't do it now, but may soon.
  | 'failed' // Anything else, also an answer that isn't the server's.

// The status alone decides, so a plain text and a problem document with one status mean the same.
const KINDS: Partial<Record<number, ApiErrorKind>> = {
  401: 'signed-out',
  403: 'refused',
  404: 'not-found',
  405: 'refused',
  409: 'conflict',
  412: 'conflict',
  429: 'busy',
  503: 'unavailable',
  504: 'unavailable',
}

/** Every failed request of the client throws this. A request that its caller ends doesn't: it stays an abort. */
export class ApiError extends Error {
  override readonly name = 'ApiError'
  readonly kind: ApiErrorKind
  /** The cause, when the answer is the API's problem document. */
  readonly code: Problem['code'] | undefined
  /** The request's ID, to show to a person. Only a problem document has one. */
  readonly traceID: Problem['traceID'] | undefined

  constructor(kind: ApiErrorKind, code?: Problem['code'], traceID?: Problem['traceID']) {
    super(kind)
    this.kind = kind
    this.code = code
    this.traceID = traceID
  }
}

// A field of a body that claims to be a problem document. The name has to be one of the contract's.
function field(body: unknown, name: keyof Problem): string | undefined {
  const value: unknown = typeof body === 'object' && body !== null ? Reflect.get(body, name) : undefined
  return typeof value === 'string' ? value : undefined
}

/** The error of an answer that says no, or whose body isn't what the answer says it is. */
export function answerError(status: number, type: string, body: string): ApiError {
  let problem: unknown
  if (type.startsWith('application/problem+json')) {
    try {
      problem = JSON.parse(body)
    } catch {
      // A cut or broken document has no code and no ID, and the status still says what happened.
    }
  }
  return new ApiError(KINDS[status] ?? 'failed', field(problem, 'code'), field(problem, 'traceID'))
}
