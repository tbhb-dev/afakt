import React from 'react'
import { DropdownMenu } from 'radix-ui'
import { ChevronDownIcon } from '@radix-ui/react-icons'
import { floatingGap } from '../_lib/space'
import { Avatar } from './avatar'
import { Button } from './button'
import './account-control.css'

export type Account =
  | { state: 'signed-in'; login: string; initials: string }
  | { state: 'signed-out' | 'signing-in' | 'expired' | 'unavailable' }

export function AccountControl({ account, onLogin, onLogout }: {
  account: Account
  onLogin: () => void
  onLogout: () => void
}) {
  if (account.state === 'signed-in') {
    return (
      <DropdownMenu.Root>
        <DropdownMenu.Trigger asChild>
          <Button className="account-trigger" aria-label={`Account for ${account.login}`}>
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
