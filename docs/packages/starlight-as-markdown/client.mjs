// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export function markdownURL() {
  return document.querySelector('link[rel="alternate"][type="text/markdown"]').href
}

export async function copyMarkdown() {
  const response = await fetch(markdownURL())
  if (!response.ok) throw new Error("Markdown request failed: " + response.status)
  await navigator.clipboard.writeText(await response.text())
}
