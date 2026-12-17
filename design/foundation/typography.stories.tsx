import { RecordText } from '../_lib/record-text'
import React from 'react'
import { useCockpit } from '../_lib/theme'
import tokens from './tokens.json'
import { historyRun as run } from '../_lib/fixtures'
import './typography.css'

export default { title: 'Foundation/Typography/1 Specimen' }

function Faces({ title, children }: React.PropsWithChildren<{ title: string }>) {
  const faces = useCockpit() ? ['IBM Plex Sans', 'IBM Plex Mono'] : ['Chivo', 'Chivo Mono']
  return (
    <main className="spec type-sheet">
      <h1>{title}</h1>
      {faces.map((name, i) => (
        <section key={name}>
          <h2>{name}</h2>
          <div className={i ? 'tbhbdev-text-code-medium' : 'tbhbdev-text-body-medium'}>{children}</div>
        </section>
      ))}
    </main>
  )
}

export const CharacterSet = () => (
  <Faces title="Character set">
    <div className="type-glyphs">
      <div>ABCDEFGHIJKLMNOPQRSTUVWXYZ</div>
      <div>abcdefghijklmnopqrstuvwxyz</div>
      <div>ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖØÙÚÛÜÝÞŒŠŽ</div>
      <div>àáâãäåæçèéêëìíîïðñòóôõöøùúûüýþÿßœšž</div>
      <div>ĀāĂăĄąĆćĈĉĊċČčĎďĐđĒēĔĕĖėĘęĚěĜĝĞğĠġĢģ</div>
      <div>ĤĥĦħĨĩĪīĬĭĮįİıĲĳĴĵĶķĸĹĺĻļĽľĿŀŁłŃńŅņŇňŉŊŋ</div>
      <div>ŌōŎŏŐőŔŕŖŗŘřŚśŜŝŞşŢţŤťŦŧŨũŪūŬŭŮůŰűŲų</div>
      <div>ŴŵŶŷŸŹźŻżſ</div>
      <div>0123456789 ¼ ½ ¾ ¹²³</div>
      <div>{'!"#$%&\'()*+,-./:;<=>?@[\\]^_`{|}~'}</div>
      <div>¡¿ «» “ ” ‘ ’ … · • – — § ¶ © ® ™ ° ¢ £ ¥ € ± × ÷ ≠ ≤ ≥ →</div>
    </div>
  </Faces>
)

const { $root: ink, ...families } = tokens.tbhbdev.text
const overrides: Record<string, Record<string, { family: { $value: string[] } }>> = tokens.$extensions['dev.tbhb.themes'].cockpit.tbhbdev.text
const roles = Object.entries(families).flatMap(([family, steps]) =>
  Object.entries(steps).map(([step, style]) => ({
    name: `tbhbdev.text.${family}.${step}`, style, override: overrides[family][step],
  })),
)

export function TypeScale() {
  return (
    <main className="spec type-sheet">
      <h1>Type scale</h1>
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: 'var(--tbhbdev-space-16)' }}>
        {['sci-fi', 'cockpit'].map(theme => <div key={theme} className={'scale-' + theme}>
          <h2>{theme === 'cockpit' ? 'Cockpit' : 'Sci-fi'}</h2>
          {roles.map(({ name, style: base, override }) => {
            const style = theme === 'cockpit' ? { ...base, ...override } : base
            const size = style.size.$value.value * 16
            return (
              <div className="type-line" key={name}>
                <small>{name}<br />
                  {size}/{Math.round(size * style.leading.$value)} px · {style.weight.$value} ·
                  {' '}{style.tracking.$value} · {style.family.$value[0]}
                </small>
                <span className={name.replaceAll('.', '-')}>Release 108 · Il1 O0 · 8,001.25</span>
              </div>
            )
          })}
        </div>)}
      </div>
    </main>
  )
}

export const Figures = () => (
  <Faces title="Figures">
    <div className="type-figures">
      {['Default', 'Lining', 'Tabular', 'Zero'].map(mode => (
        <div key={mode} data-figures={mode}>
          <small>{mode}</small>
          <div>0123456789</div>
          <div>10,008.00</div>
          <div>1,111.08</div>
          <div>888.50</div>
          <div>0.01</div>
          <div>O0 00 O0</div>
        </div>
      ))}
    </div>
    <p className="muted">The Zero column requests the OpenType “zero” alternate.
      Compare the shape with the default zero in each face.</p>
  </Faces>
)

export const Legibility = () => (
  <Faces title="Legibility">
    {[100, 200].map(percent => (
      <div key={percent}>
        <small>{percent}%</small>
        <p style={{ zoom: percent / 100 }}>
          Il1 O0 rn m 5S 8B<br />
          {run.name}<br />{run.sha}<br />
          <RecordText>{run.issue.id}</RecordText> · <RecordText>SG-1101 · SG-8058</RecordText>
        </p>
      </div>
    ))}
  </Faces>
)

export const MatchingHeights = () => (
  <main className="spec type-sheet">
    <h1>Matching heights</h1>
    {roles.map(({ name }) => (
      <div className="type-line" key={name}>
        <small>{name}</small>
        <span className={name.replaceAll('.', '-')}>Hxgj 018 <code>Hxgj 018</code></span>
      </div>
    ))}
  </main>
)
