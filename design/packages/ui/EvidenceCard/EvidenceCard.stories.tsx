import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { RecordText } from '../RecordText/RecordText'
import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsObservations as observations } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import React from 'react'
import { expect, within } from 'storybook/test'
import { EvidenceCard } from './EvidenceCard'

export default { tags: ['experimental'], title: 'Components/Evidence card', component: EvidenceCard }
export const Default = () => (
  <div className="designed">
    {['Pass', 'Mismatch', 'Pending', 'Missing', 'Superseded'].map(
      (state, i) => (
        <EvidenceCard
          key={state}
          state={state}
          revision={'r' + (43 - i)}
          observed={
            [
              'HTTP 200 in 840 ms',
              'HTTP 503 in 1.2 seconds',
              'Checking',
              'No observation',
              'Replaced by r40',
            ][i]
          }
          source={'#receipt' + i} attempt={exampleTimes.attempt}
        />
      ),
    )}
    <ol>
      {[
        '200 · 840 ms',
        '503 · 1200 ms',
        'Started',
        'Log unavailable',
        'Archived',
      ].map((v, i) => (
        <li id={'receipt' + i} key={v}>
          <RecordText>r{43 - i} · {v}</RecordText>
        </li>
      ))}
    </ol>
  </div>
)

function evidence(state: keyof typeof observations) {
  return (
    <Example page="Releases and versions">
      <EvidenceCard state={state} revision="r43" observed={observations[state]} source="#receipt" attempt={exampleTimes.attempt} />
      <p id="receipt"><RecordText>Registry log · r43 · {observations[state]}</RecordText></p>
    </Example>
  )
}
export const Pass = {
  render: () => evidence('Pass'),
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    await expect(within(canvasElement).getByRole('link', { name: /r43/ })).toHaveAttribute('href', '#receipt')
  },
}
export const Mismatch = () => evidence('Mismatch')
export const Pending = () => evidence('Pending')
export const Missing = () => evidence('Missing')
export const Superseded = () => evidence('Superseded')

export const Hover = {
  render: Pass.render,
  play: interaction('.designed article a', 'hover'),
}

export const Focus = {
  render: Pass.render,
  play: interaction('.designed article a', 'focus'),
}
