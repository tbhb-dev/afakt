import React from 'react'
import { hues, scales } from '@afakt/ui'
import { tokens } from '@afakt/tokens'
import './color-scales.css'

export default { title: 'Foundation/Color/1 Scales' }

const neutrals = ['gray', 'mauve', 'slate', 'sage', 'olive', 'sand']
const status = [
  'red',
  'ruby',
  'tomato',
  'orange',
  'amber',
  'yellow',
  'grass',
  'green',
  'jade',
  'blue',
]
const accents = hues.filter(
  (hue) => !neutrals.includes(hue) && !status.includes(hue),
)
const meanings = [
  'App background',
  'Subtle background',
  'Component',
  'Component hover',
  'Component active',
  'Subtle border',
  'Border',
  'Strong border',
  'Solid',
  'Solid hover',
  'Muted text',
  'Text',
]
const variants = [
  { suffix: '', label: 'sRGB' },
  { suffix: 'A', label: 'Alpha' },
  ...(CSS.supports('color', 'color(display-p3 1 0 0)')
    ? [
        { suffix: 'P3', label: 'Display P3' },
        { suffix: 'P3A', label: 'Display P3 alpha' },
      ]
    : []),
]

// Convert opaque P3 channels separately to avoid rounding premultiplied alpha.
const ctx = document
  .createElement('canvas')
  .getContext('2d', { willReadFrequently: true })!
function hex(color: string) {
  if (color.startsWith('#')) return color
  const [rgb, alpha] = color.slice(0, -1).split(' / ')
  ctx.fillStyle = rgb + ')'
  ctx.fillRect(0, 0, 1, 1)
  const bytes = Array.from(ctx.getImageData(0, 0, 1, 1).data.slice(0, 3))
  if (alpha) bytes.push(Math.round(Number(alpha) * 255))
  return '#' + bytes.map((v) => v.toString(16).padStart(2, '0')).join('')
}

function luminance(...layers: string[]) {
  for (const layer of layers) {
    ctx.fillStyle = layer
    ctx.fillRect(0, 0, 1, 1)
  }
  const [r, g, b] = Array.from(ctx.getImageData(0, 0, 1, 1).data, (byte) => {
    const c = byte / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function Contrast({ steps }: { steps: string[] }) {
  const canvas = tokens.tbhbdev.canvas.$value.hex
  return (
    <div className="ratios">
      {[0, 1].map((i) =>
        [10, 11].map((j) => {
          const bg = luminance(canvas, steps[i])
          const fg = luminance(canvas, steps[i], steps[j])
          const ratio = (Math.max(bg, fg) + 0.05) / (Math.min(bg, fg) + 0.05)
          return (
            <span key={i + '-' + j} style={{ background: steps[i] }}>
              <b style={{ color: steps[j] }}>
                {j + 1} on {i + 1}
              </b>{' '}
              {ratio.toFixed(2)}:1
            </span>
          )
        }),
      )}
    </div>
  )
}

function Swatch({ color }: { color: string }) {
  return (
    <div title={color}>
      <div className="chip" style={{ background: color }} />
      <code>{hex(color)}</code>
    </div>
  )
}

function Group({
  title,
  names,
  compare = false,
}: {
  title: string
  names: string[]
  compare?: boolean
}) {
  return (
    <section className="scales">
      <div className="eyebrow">Radix Colors / Dark</div>
      <h1>{title}</h1>
      <p className="muted">
        Steps 3–5 are component backgrounds. Alpha layers use the canvas (
        {tokens.tbhbdev.canvas.$value.hex}). WCAG ratios use sRGB. P3 hex values
        are sRGB approximations. Hover for the source value.
      </p>
      {variants.map(({ suffix, label }) => {
        const rows = names.map((name) => ({
          name,
          steps: Object.values(scales[name + 'Dark' + suffix]),
        }))
        return (
          <section key={label}>
            <h2>{label}</h2>
            {compare ? (
              <div className="comparison">
                <strong>Step</strong>
                {names.map((name) => (
                  <strong key={name}>{name}</strong>
                ))}
                {meanings.map((meaning, i) => (
                  <React.Fragment key={meaning}>
                    <span>
                      {i + 1} · {meaning}
                    </span>
                    {rows.map(({ name, steps }) => (
                      <Swatch key={name} color={steps[i]} />
                    ))}
                  </React.Fragment>
                ))}
                <strong>WCAG</strong>
                {rows.map(({ name, steps }) => (
                  <Contrast key={name} steps={steps} />
                ))}
              </div>
            ) : (
              rows.map(({ name, steps }) => (
                <article key={name}>
                  <header>
                    <h3>{name}</h3>
                    <Contrast steps={steps} />
                  </header>
                  <div className="steps">
                    {steps.map((color, i) => (
                      <div key={i}>
                        <strong>{i + 1}</strong>
                        <small>{meanings[i]}</small>
                        <Swatch color={color} />
                      </div>
                    ))}
                  </div>
                </article>
              ))
            )}
          </section>
        )
      })}
    </section>
  )
}

export const Neutrals = () => <Group title="Neutrals" names={neutrals} />
export const Accents = () => <Group title="Accents" names={accents} />
export const StatusReadyHues = () => (
  <Group title="Status-ready hues" names={status} />
)
StatusReadyHues.storyName = 'Status-ready hues'
export const CompareNeutrals = () => (
  <Group title="Compare neutrals" names={neutrals} compare />
)
