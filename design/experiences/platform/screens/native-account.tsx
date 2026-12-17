import React, { useState } from 'react'
import { AccountControl, type Account } from '../../../components/account-control'
import { accounts } from '../../../_lib/fixtures/sb-c43-platform-parity-new-components'
import { MacWindow } from '../../../platforms/macos/stories/window'

type Props = { state: keyof typeof accounts }

export function MacAccount({ state }: Props) {
  return <MacWindow size="wide" defaultAccount={accounts[state]} />
}

export function Profile({ state }: Props) {
  const [account, set] = useState<Account>(accounts[state])
  return <>
    <h1>Profile</h1>
    <h2>Sky Route account</h2>
    <AccountControl account={account} onLogin={() => set(accounts.typical)} onLogout={() => set(accounts.empty)} />
  </>
}
