import React from 'react'
import { CommandReceipt } from './CommandReceipt'

export default { tags: ['experimental'], title: 'Components/Command receipt', component: CommandReceipt }

export const Default = () => {
  const [found, setFound] = React.useState(false)
  return found
    ? <CommandReceipt action="Hold factory North" id="CMD-24" stage="Accepted" />
    : <CommandReceipt action="Hold factory North" id="CMD-24" stage="Delivery unknown"
        onLookup={() => setFound(true)} />
}

export const Progress = () => (
  <>
    <CommandReceipt action="Start run" id="CMD-25" stage="Submitted" />
    <CommandReceipt action="Start run" id="CMD-26" stage="Accepted" />
    <CommandReceipt action="Start run" id="CMD-27" stage="Executing" />
    <CommandReceipt action="Start run" id="CMD-28" stage="Verified" />
  </>
)
