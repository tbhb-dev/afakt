import assert from 'node:assert/strict'

export function linearRgb(hex) {
  assert.match(hex, /^#[\da-f]{6}$/i)
  return hex.slice(1).match(/../g).map(pair => {
    const c = parseInt(pair, 16) / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
}

export function luminance(hex) {
  const [r, g, b] = linearRgb(hex)
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
