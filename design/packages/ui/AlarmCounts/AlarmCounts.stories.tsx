import React from 'react'
import { AlarmCounts } from './AlarmCounts'

export default { tags: ['experimental'], title: 'Components/Alarm counts', component: AlarmCounts }

export const ByLevel = () => <AlarmCounts counts={{ now: 1, today: 2 }} />
export const NobodyHasToAct = () => <AlarmCounts counts={{ now: 0, today: 0 }} />
export const Unknown = () => <AlarmCounts />
