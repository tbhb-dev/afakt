import * as colors from '@radix-ui/colors'

export const scales: Record<string, Record<string, string>> = colors
export const hues = Object.keys(scales)
  .filter((key) => key.endsWith('Dark'))
  .map((key) => key.slice(0, -4))

export const radixSteps = new Map(
  hues.flatMap((hue) =>
    Object.values(scales[hue + 'Dark']).map(
      (hex, i) => [hex, hue + ' ' + (i + 1)] as const,
    ),
  ),
)
