import React from 'react'
import { AspectRatio } from './AspectRatio'
import { FixturesHistoryRun as historyRun } from '@afakt/fixtures'

export default {
  title: 'Components/Aspect ratio',
  tags: ['autodocs'],
  component: AspectRatio,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: { component: 'Layout only. No keyboard interaction.' },
    },
  },
}
const Example = ({ ratio = 16 / 9 }) => (
  <div style={{ width: 'var(--afakt-layout-width-label)' }}>
    <AspectRatio ratio={ratio}>
      {historyRun.issue.id} · Build preview
    </AspectRatio>
  </div>
)
export const Default = () => <Example />
export const Square = () => <Example ratio={1} />
export const Portrait = () => <Example ratio={3 / 4} />
