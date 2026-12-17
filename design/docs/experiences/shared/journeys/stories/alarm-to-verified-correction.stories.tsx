import React from 'react'
import { Journey } from './session-journey'
import { expect, userEvent, within } from 'storybook/test'
import { SbC52AlarmToVerifiedCorrectionJourneySteps as steps, type SbC52AlarmToVerifiedCorrectionJourneyStep as Step } from '@afakt/fixtures'

export default {
  title: 'Experiences/Shared/Journeys/Alarm to verified correction',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow="alarm" start={start} />,
}

export const Tripped = { args: { start: 'Alarm' } }
export const Degraded = { args: { start: 'Degraded' } }
export const Incident = { args: { start: 'Incident' } }
export const Diagnosis = { args: { start: 'Diagnosis' } }
export const Merged = { args: { start: 'Merged' } }
export const Cleared = { args: { start: 'Cleared' } }
export const Report = { args: { start: 'Report' } }
export const Verified = { args: { start: 'Verified' } }
export const Nominal = { args: { start: 'Nominal' } }
export const Stuck = { args: { start: 'Stuck' } }

export const Play = {
  ...Tripped,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    for (const branch of [true, false]) {
      let step = 'Alarm' as Step
      while (step !== 'Nominal') {
        const controls = within(await canvas.findByTestId(step))
        const [, action, next]: readonly [string, string, Step] = steps[step] as readonly [string, string, Step]
        const stuck = branch && step === 'Diagnosis'
        await userEvent.click(controls.getByRole('button', { name: stuck ? 'Repeat finding on three heads' : action }))
        step = stuck ? 'Stuck' : next
        if (step === 'Stuck') {
          await expect(await canvas.findByText(/Escalated to Alex/)).toBeVisible()
          await userEvent.click(canvas.getByRole('button', { name: 'Start over' }))
          break
        }
      }
    }
    const message = await canvas.findByText((_, element) =>
      element?.tagName === 'P' && element.textContent.includes('released the epoch 84 drain'))
    await expect(message).toBeVisible()
  },
}
