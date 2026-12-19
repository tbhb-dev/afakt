import React from 'react'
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
