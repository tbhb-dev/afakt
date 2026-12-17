import tokens from '../foundation/tokens.json'

// Radix positioning accepts CSS pixels, while spacing follows the root size.
export function floatingGap() {
  return tokens.tbhbdev.space[8].$value.value * parseFloat(getComputedStyle(document.documentElement).fontSize)
}
