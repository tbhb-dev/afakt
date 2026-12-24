import React from 'react'
import { DropdownMenu } from 'radix-ui'
import { ChevronDownIcon } from '@radix-ui/react-icons'
import { floatingGap } from '@afakt/tokens'
import { Avatar } from '../Avatar/Avatar'
import { Button } from '../Button/Button'
import './AccountControl.css'

export type Account =
  | { state: 'signed-in'; login: string; initials: string }
  | { state: 'signed-out' | 'signing-in' | 'expired' | 'unavailable' }

export function AccountControl({ account, onLogin, onLogout }: {
  /** Whose session it is, or why there is none. */
  account: Account
  /** Runs when a reader selects the login button. */
  onLogin: () => void
  /** Runs when a reader selects Log out in the account menu. */
  onLogout: () => void
}) {
  if (account.state === 'signed-in') {
    return (
      <DropdownMenu.Root>
        <DropdownMenu.Trigger asChild>
          <Button className="account-trigger" aria-description="Account menu">
            <Avatar name={account.initials.split('').join(' ')} />
            <span>{account.login}</span>
            <ChevronDownIcon />
          </Button>
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content className="rx-panel" align="end" sideOffset={floatingGap()}>
            <DropdownMenu.Item className="rx-item" onSelect={onLogout}>Log out</DropdownMenu.Item>
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
    )
  }

  if (account.state === 'unavailable') return <span role="status">Identity unavailable</span>
  if (account.state === 'signing-in') return <span role="status">Signing in…</span>
  if (account.state === 'expired') return (
    <div className="rx-row">
      <span role="status">Session expired</span>
      <Button primary onClick={onLogin}>Log in again</Button>
    </div>
  )
  return <Button primary onClick={onLogin}>Log in with GitHub</Button>
}
