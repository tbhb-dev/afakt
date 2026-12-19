import React from 'react'
import { ModeChip } from './ModeChip'

export default { tags: ['experimental'], title: 'Components/Mode chip', component: ModeChip }

export const Default = () => (
  <div className="rx-row">
    <ModeChip mode="Automatic" />
    <ModeChip mode="Held" />
    <ModeChip mode="Manual" />
  </div>
)
