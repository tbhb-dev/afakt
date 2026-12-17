import React from 'react'
import { NavigationMenu } from './navigation-menu'
import { issues, hosts } from '../_lib/fixtures'
import { interaction } from '../_lib/interaction'
export default {
  title: 'Components/Navigation Menu',
  tags: ['autodocs'],
  component: NavigationMenu,
  parameters: {
    layout: 'centered',
    docs: {
      story: { inline: false, height: 340 },
      description: {
        component:
          'Left and Right move between triggers. Down enters the links. Escape closes the panel.',
      },
    },
  },
}
const Example = (
  props: Omit<React.ComponentProps<typeof NavigationMenu>, 'groups'>,
) => (
  <NavigationMenu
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
