import * as colors from '@radix-ui/colors'

export const scales: Record<string, Record<string, string>> = colors
export const hues = Object.keys(scales)
  .filter((key) => key.endsWith('Dark'))
  .map((key) => key.slice(0, -4))
