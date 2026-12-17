import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MetricCard } from './card'
import { MetricDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Metric/Card',
  component: MetricCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="card" View={MetricCard} Detail={MetricDetail} />
)
