import React from 'react'
import { Journey } from './session-journey'
import { expect, userEvent, within } from 'storybook/test'
import { SbC48IssueToProductionJourneySteps as steps, type SbC48IssueToProductionJourneyStep as Step, SbC48IssueToProductionJourneyPullRequest as pullRequest } from '@afakt/fixtures'

export default {
  title: 'Experiences/Shared/Journeys/Issue to production',
  parameters: { layout: 'fullscreen' },
  render: ({ start }: { start: string }) => <Journey key={start} flow="issue" start={start} />,
}

export const Backlog = { args: { start: 'Backlog' } }
export const Todo = { args: { start: 'Todo' } }
export const Ready = { args: { start: 'Ready' } }
export const Build = { args: { start: 'Build' } }
export const Opened = { args: { start: 'Opened' } }
export const Blocked = { args: { start: 'Blocked' } }
export const Fixed = { args: { start: 'Fixed' } }
export const Approved = { args: { start: 'Approved' } }
export const Reapproved = { args: { start: 'Reapproved' } }
export const Merged = { args: { start: 'Merged' } }
export const Release = { args: { start: 'Release' } }
export const Dqt = { args: { start: 'Dqt' } }
export const Prd = { args: { start: 'Prd' } }
export const Done = { args: { start: 'Done' } }

export const Play = {
  ...Backlog,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    for (const block of [false, true]) {
      let step = 'Backlog' as Step
      do {
        const controls = within(await canvas.findByTestId(step))
        const [, action, next]: readonly [string, string, Step] = steps[step] as readonly [string, string, Step]
        const branch = block && step === 'Opened'
        await userEvent.click(controls.getByRole('button', { name: branch ? 'Request changes' : action }))
        step = branch ? 'Blocked' : next
      } while (step !== 'Done')
      const done = within(await canvas.findByTestId('Done'))
      const approval = 'Approved PR #418 at ' + pullRequest('Done', block).head
      const message = canvas.getByText((_, element) =>
        element?.tagName === 'P' && element.textContent.includes(approval))
      await expect(message).toBeVisible()
      if (!block) await userEvent.click(done.getByRole('button', { name: 'Start over' }))
    }
  },
}
