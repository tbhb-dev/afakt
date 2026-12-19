import React from 'react'
import { CountBadge } from './CountBadge'

export default { tags: ['experimental'], title: 'Components/Count badge', component: CountBadge }

export const Default = () => (
  <div className="rx-row">
    Waiting <CountBadge value={0} />
    Running <CountBadge value={3} />
    Failed <CountBadge value={1} fault />
  </div>
)
