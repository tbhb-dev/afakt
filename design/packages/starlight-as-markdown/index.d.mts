// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function address(url: string, page: string): string
export function writeMarkdown(tree: unknown, metadata: { title: string; description: string }): string
export function convert(body: string, options: {
  title: string
  description: string
  isMdx?: boolean
  registry?: Record<string, unknown>
  before?: unknown[]
  after?: unknown[]
  resolve: (url: string) => string
  image: (url: string, alt?: string) => string
  diagram: (url: string) => string
  transform?: (tree: unknown) => void
}): string
