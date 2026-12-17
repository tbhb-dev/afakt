import React from 'react'
import { AlarmDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Alarm/Detail',
  component: AlarmDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="alarm" layout="detail" View={AlarmDetail} />
)
