import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ParkRecordListRow } from './list-row'
import { ParkRecordDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Park record/List row',
  component: ParkRecordListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="list-row" View={ParkRecordListRow} Detail={ParkRecordDetail} />
)
