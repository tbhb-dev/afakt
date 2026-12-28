import { light } from './values.mjs'

// Radix positioning accepts CSS pixels, while spacing follows the root size.
export function floatingGap() {
  return parseFloat(String(light['space.8'])) * parseFloat(getComputedStyle(document.documentElement).fontSize)
}
