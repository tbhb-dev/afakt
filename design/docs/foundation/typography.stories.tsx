import React from 'react'
import { tokens } from '@afakt/tokens'
import './typography.css'

export default { tags: ['draft'], title: 'Foundation/Typography/1 Specimen' }

function Faces({ title, children }: React.PropsWithChildren<{ title: string }>) {
  const faces = ['IBM Plex Sans', 'IBM Plex Mono']
  return (
    <main className="spec type-sheet">
      <h1>{title}</h1>
      {faces.map((name, i) => (
        <section key={name}>
          <h2>{name}</h2>
          <div className={i ? 'afakt-text-code-medium' : 'afakt-text-body-medium'}>{children}</div>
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

export function TypeScale() {
  return (
    <main className="spec type-sheet">
      <h1>Type scale</h1>
      {Object.entries(tokens.semantic.text).map(([name, token]) => (
        <div className="type-line" key={name}>
          <small>{name}<br />{token.$description}</small>
          <span className={'afakt-text-' + name}>Release 108 · Il1 O0 · 8,001.25</span>
        </div>
      ))}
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
          Build 812<br />a72b56cd<br />
          <code>SG-192</code> · <code>SG-1101 · SG-8058</code>
        </p>
      </div>
    ))}
  </Faces>
)

export const MatchingHeights = () => (
  <main className="spec type-sheet">
    <h1>Matching heights</h1>
    {Object.keys(tokens.semantic.text).map((name) => (
      <div className="type-line" key={name}>
        <small>{name}</small>
        <span className={'afakt-text-' + name}>Hxgj 018 <code>Hxgj 018</code></span>
      </div>
    ))}
  </main>
)
