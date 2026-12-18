import React from 'react'
import { QueuePosition } from './QueuePosition'

export default { title: 'Components/Queue position', component: QueuePosition }

export const Default = () => (
  <ul>
    <li><QueuePosition position={1} /></li>
    <li><QueuePosition position={4} /></li>
    <li><QueuePosition position={null} /></li>
  </ul>
)
