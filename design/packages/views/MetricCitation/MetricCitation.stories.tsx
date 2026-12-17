import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MetricCitation } from './MetricCitation'
import { MetricDetail } from '../MetricDetail/MetricDetail'

export default {
  title: 'Platforms/Web/Views/Metric/Citation',
  component: MetricCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="citation" View={MetricCitation} Detail={MetricDetail} />
)
