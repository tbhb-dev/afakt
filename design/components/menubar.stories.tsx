import React from 'react'
import { Menubar } from './menubar'
import { issues, hosts } from '../_lib/fixtures'
import { interaction } from '../_lib/interaction'
export default {
  title: 'Components/Menubar',
  tags: ['autodocs'],
  component: Menubar,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Enter or Space opens the menu. Use arrows to navigate, Enter to choose and Escape to close.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof Menubar>, 'groups'>,
) => (
  <Menubar
    groups={[
      { label: 'Issues', items: issues.slice(0, 3).map((i) => i.id) },
      { label: 'Hosts', items: hosts },
    ]}
    {...props}
  />
)
export const Default = () => <Example />
export const Open = () => <Example defaultValue="Issues" />
export const Disabled = () => <Example disabled />
export const Hover = {
  render: () => <Default />,
  play: interaction('button', 'hover'),
}
export const Focus = {
  render: () => <Default />,
  play: interaction('button', 'focus'),
}
