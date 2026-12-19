import { Screen } from '@afakt/fixtures'
import { SbC32PatternStatesBAutumnChange as autumnChange } from '@afakt/fixtures'
import { TimesSample as sample } from '@afakt/fixtures'
import React from 'react'
import { TimesExamples as examples } from '@afakt/fixtures'
import { Time, TimeZoneProvider } from './Time'

export default { tags: ['experimental'], title: 'Components/Time', component: Time }

export const LocalAndUTC = () => (
  <table className="spec">
    <caption>Local uses the device zone. The spring change is visible in New York.</caption>
    <thead>
      <tr><th>Instant</th><th>Local</th><th>UTC</th></tr>
    </thead>
    <tbody>
      {examples.map(([label, iso]) => (
        <tr key={iso}>
          <th scope="row">{label}</th>
          {(['local', 'UTC'] as const).map((zone) => (
            <td key={zone}>
              <TimeZoneProvider initial={zone}>
                <Time iso={iso} date />
              </TimeZoneProvider>
            </td>
          ))}
        </tr>
      ))}
    </tbody>
  </table>
)

export const ClockOnly = () => (
  <Screen title="Receiver health">
    <p>Last good observation · <Time iso={sample.lastGood} /></p>
  </Screen>
)

export const WithDate = () => (
  <Screen title="Deployment history">
    <p>Standby enabled · <Time date iso={sample.deploy} /></p>
  </Screen>
)

function Boundary({ title, instants }: { title: string; instants: string[] }) {
  return (
    <Screen title={title}>
      {instants.map((iso, i) => (
        <section className="cell" key={iso}>
          <h2>{i ? 'After' : 'Before'}</h2>
          <Time date iso={iso} />
          <TimeZoneProvider initial="UTC">
            <span>UTC reference · <Time date iso={iso} /></span>
          </TimeZoneProvider>
        </section>
      ))}
    </Screen>
  )
}

export const Midnight = () => (
  <Boundary title="Date change in UTC" instants={examples.slice(0, 2).map(([, iso]) => iso)} />
)
export const SpringForward = () => (
  <Boundary title="Spring transition in New York" instants={examples.slice(2).map(([, iso]) => iso)} />
)
export const RepeatedHour = () => (
  <Boundary title="Autumn transition in New York" instants={autumnChange} />
)
