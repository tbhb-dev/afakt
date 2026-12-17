import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MetricCitation } from './citation'
import { MetricDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Metric/Citation',
  component: MetricCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="citation" View={MetricCitation} Detail={MetricDetail} />
)
