import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ParkRecordListRow } from './ParkRecordListRow'
import { ParkRecordDetail } from '../ParkRecordDetail/ParkRecordDetail'

export default {
  title: 'Platforms/Web/Views/Park record/List row',
  component: ParkRecordListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="list-row" View={ParkRecordListRow} Detail={ParkRecordDetail} />
)
