import React from 'react'
import { AlarmListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Alarm/List row',
  component: AlarmListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="alarm" layout="list-row" View={AlarmListRow} />
)
