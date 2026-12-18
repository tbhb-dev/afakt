import tokens from './tokens.json'

// Radix positioning accepts CSS pixels, while spacing follows the root size.
export function floatingGap() {
  return parseFloat(tokens.base.space[8].$value) * parseFloat(getComputedStyle(document.documentElement).fontSize)
}
