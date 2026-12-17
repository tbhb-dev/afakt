import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MetricListRow } from './MetricListRow'
import { MetricDetail } from '../MetricDetail/MetricDetail'

export default {
  title: 'Platforms/Web/Views/Metric/List row',
  component: MetricListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="list-row" View={MetricListRow} Detail={MetricDetail} />
)
