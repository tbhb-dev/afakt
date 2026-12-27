import { RecordText } from '../RecordText/RecordText'
import { expect } from 'storybook/test'
import React from 'react'
import { Progress } from './Progress'
import { FixturesHistoryRun as historyRun } from '@afakt/fixtures'

export default {
  tags: ['experimental'],
  title: 'Components/Progress',
  component: Progress,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Use neutral gray 12 for the completed portion. Read-only progress is announced without a tab stop.',
      },
    },
  },
}
const total = Object.values(historyRun.checks).reduce((a, b) => a + b, 0)
const Example = ({
  value = historyRun.checks.passed,
}: {
  value?: number | null
}) => (
  <div className="rx-stack">
    <RecordText>{historyRun.issue.id} ·{' '}
    {value == null ? 'Checking…' : `${value} of ${total} passed`}</RecordText>
    <Progress aria-label="Checks passed" value={value} max={total} />
  </div>
)
export const Default = {
  render: () => <Example />,
  play: async ({ canvas }) => {
    const bar = canvas.getByRole('progressbar')
    await expect(bar).toHaveAttribute('aria-valuenow', String(historyRun.checks.passed))
    await expect(bar).toHaveAttribute('aria-valuemax', String(total))
  },
}
export const Empty = () => <Example value={0} />
export const Loading = () => <Example value={null} />
export const Complete = () => <Example value={total} />
