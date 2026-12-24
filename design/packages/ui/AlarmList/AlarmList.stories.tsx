import React from 'react'
import { AlarmsLevelsAndStates as levelsAndStates, AlarmsReadAt as readAt } from '@afakt/fixtures'
import { AlarmsDates as dates, AlarmsLongText as longText, AlarmsWhoHasIt as whoHasIt } from '@afakt/fixtures'
import { AlarmList } from './AlarmList'
import Example from './AlarmsAndSummary.example'

export default { tags: ['experimental'], title: 'Components/Alarm list', component: AlarmList }

export const LevelsAndStates = () => <AlarmList alarms={levelsAndStates} readAt={readAt} />
export const WhoHasIt = () => <AlarmList alarms={whoHasIt} readAt={readAt} />
export const Dates = () => <AlarmList alarms={dates} readAt={readAt} />
export const LongText = () => <AlarmList alarms={longText} readAt={readAt} />
export const NobodyHasToAct = () => <AlarmList alarms={levelsAndStates.filter(alarm => alarm.state === 'closed')} readAt={readAt} />
export const AlarmsAndSummary = () => <Example />
