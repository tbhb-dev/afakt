import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { expect, within } from 'storybook/test'
import { Slider } from './Slider'
import { FixturesHistoryRun as historyRun, FixturesHosts as hosts } from '@afakt/fixtures'
import { interaction } from '@afakt/fixtures'
export default {
  tags: ['experimental'],
  title: 'Components/Slider',
  component: Slider,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Use neutral gray 12 for the track value and thumb. Arrow keys adjust by one. Home and End jump to the limits.',
      },
    },
  },
}
const Example = ({ initial = historyRun.checks.running, ...props }) => {
  const [value, set] = React.useState([initial])
  return (
    <div>
      <RecordText>{hosts[0]} · {value} parallel checks</RecordText>
      <Slider value={value} onValueChange={set} min={1} max={12} {...props} />
    </div>
  )
}
export const Default = () => <Example />
export const Minimum = () => <Example initial={1} />
export const Maximum = () => <Example initial={12} />
export const Invalid = () => <Example invalid />
export const Disabled = () => <Example disabled />
export const Hover = {
  render: () => <Default />,
  play: interaction('[role=slider]', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('[role=slider]', 'focus'),
}
export const Range = () => (
  <div className="rx-stack">
    <RecordText>{hosts[1]} · Parallel checks</RecordText>
    <Slider min={1} max={12} defaultValue={[3, 9]} />
  </div>
)
export const InitialValue = {
  tags: ['test-case'],
  render: () => <Slider defaultValue={[42]} />,
  play: async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    await expect(within(canvasElement).getByRole('slider')).toHaveAttribute('aria-valuenow', '42')
  },
}
