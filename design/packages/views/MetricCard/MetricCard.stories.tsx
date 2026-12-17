import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MetricCard } from './MetricCard'
import { MetricDetail } from '../MetricDetail/MetricDetail'

export default {
  title: 'Platforms/Web/Views/Metric/Card',
  component: MetricCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="card" View={MetricCard} Detail={MetricDetail} />
)
