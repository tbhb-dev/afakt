import React from 'react'
import { expect, fn, userEvent, within } from 'storybook/test'
import { AccountControl } from './AccountControl'

export default { tags: ['experimental'], title: 'Components/Account control', component: AccountControl }

export function SignedIn() {
  const [active, setActive] = React.useState(true)
  return <AccountControl
    account={active ? { state: 'signed-in', initials: 'AC', login: 'achen' } : { state: 'signed-out' }}
    onLogin={() => setActive(true)}
    onLogout={() => setActive(false)}
  />
}

export const SessionExpired = {
  tags: ['test-case'],
  args: {
    account: { state: 'expired' as const },
    onLogin: fn(),
    onLogout: fn(),
  },
  render: (args: React.ComponentProps<typeof AccountControl>) => <AccountControl {...args} />,
  play: async ({ args, canvasElement }: { args: React.ComponentProps<typeof AccountControl>; canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    await userEvent.click(canvas.getByRole('button', { name: 'Log in again' }))
    expect(args.onLogin).toHaveBeenCalledOnce()
  },
}
