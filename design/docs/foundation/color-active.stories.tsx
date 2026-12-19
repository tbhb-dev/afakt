import React from 'react'
import { scales } from '@afakt/ui'
import './color.css'

export default { tags: ['draft'], title: 'Foundation/Color/1 Scales' }

const groups = ['Page', 'Pane', 'Rest', 'Hover', 'Press', 'Divider', 'Border', 'Strong', 'Solid', 'Hover', 'Label', 'Body']

export function Theme() {
  return (
  <section className="color-demo">
    <h1>Color scales</h1>
    <p>These swatches show the current tokens. Use a bold label and gray 12 outline for primary actions.</p>
    {Object.entries({ slate: 'Slate', cyan: 'Cyan', amber: 'Amber', red: 'Red', plum: 'Plum' }).map(([name, label]) => (
      <section key={name}>
        <h2>{label}</h2>
        <div className="color-ramp">
          {Object.values(scales[name + 'Dark']).map((hex, index) => (
            <div key={hex}>
              <span style={{ background: `var(--afakt-palette-${name}-${index + 1})` }} />
              <b>{index + 1}</b>
              <small>{groups[index]}</small>
            </div>
          ))}
        </div>
      </section>
    ))}
  </section>
)
}
