// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function malformedException(value: unknown): boolean {
  if (typeof value !== "string") return value !== null && typeof value === "object" && Object.values(value).some(malformedException)
  return [...value.matchAll(/ast-grep-ignore:?(.*)/g)].some(([, value]) =>
    !/^\s*(?:[a-z0-9]+(?:-[a-z0-9]+)*-[0-9]{3}|<rule-id>)\s+--\s+\S/.test(value!))
}
