import { RecordText } from '../_lib/record-text'
import React from 'react'
import { Slider } from './slider'
import { historyRun, hosts } from '../_lib/fixtures'
import { interaction } from '../_lib/interaction'
export default {
  title: 'Components/Slider',
  tags: ['autodocs'],
  component: Slider,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component: 'Arrow keys adjust by one. Home and End jump to the limits.',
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
