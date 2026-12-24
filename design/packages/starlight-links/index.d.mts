// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function generateId(input: { entry: string; data: Record<string, unknown> }): string
export function copyLink(href: string): string
export function resolveLink(value: string, fileURL: URL, root: string, base: string, parse: (source: string) => Record<string, unknown>): string | undefined
