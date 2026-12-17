import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MetricListRow } from './list-row'
import { MetricDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Metric/List row',
  component: MetricListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="list-row" View={MetricListRow} Detail={MetricDetail} />
)
