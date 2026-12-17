import tokens from './tokens.json'

// Radix positioning accepts CSS pixels, while spacing follows the root size.
export function floatingGap() {
  return tokens.afakt.space[8].$value.value * parseFloat(getComputedStyle(document.documentElement).fontSize)
}
