import React from 'react'
import { SbC10PatternsRecords as records } from '@afakt/fixtures'
import { LinkedRecords } from './LinkedRecords'

export default { tags: ['experimental'], title: 'Components/Linked records', component: LinkedRecords }

function Example({ stale = false }) {
  const [selected, select] = React.useState<number>()
  return <>
    <LinkedRecords items={records} alarm={false} stale={stale} inspect={select} />
    <div role="status">{selected !== undefined && records[selected].title}</div>
  </>
}

export const Default = () => <Example />
export const Stale = () => <Example stale />
