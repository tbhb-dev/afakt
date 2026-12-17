import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ParkRecordCard } from './card'
import { ParkRecordDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Park record/Card',
  component: ParkRecordCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="card" View={ParkRecordCard} Detail={ParkRecordDetail} />
)
