import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PersonDetail } from './PersonDetail'

export default {
  title: 'Platforms/Web/Views/Person/Detail',
  component: PersonDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="detail" View={PersonDetail} Detail={PersonDetail} />
)
