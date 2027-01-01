// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function relativePath(from: string, to: string, paths?: { relative(from: string, to: string): string; sep: string }): string
export function generateId(input: { entry: string; data: Record<string, unknown> }): string
export function copyLink(href: string): string
export function resolveLink(value: string, fileURL: URL, root: string, base: string, parse: (source: string) => Record<string, unknown>): string | undefined
