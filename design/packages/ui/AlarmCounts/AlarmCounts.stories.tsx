import React from 'react'
import { AlarmCounts } from './AlarmCounts'

export default { tags: ['experimental'], title: 'Components/Alarm counts', component: AlarmCounts }

export const ByArea = () => (
  <AlarmCounts alarms={[
    { area: 'Release', priority: 1, acknowledged: false },
    { area: 'Release', priority: 3, acknowledged: true },
    { area: 'Storage', priority: 2, acknowledged: true },
  ]} />
)
