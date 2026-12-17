import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MetricDetail } from './MetricDetail'

export default {
  title: 'Platforms/Web/Views/Metric/Detail',
  component: MetricDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="detail" View={MetricDetail} Detail={MetricDetail} />
)
