import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ParkRecordDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Park record/Detail',
  component: ParkRecordDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="detail" View={ParkRecordDetail} Detail={ParkRecordDetail} />
)
