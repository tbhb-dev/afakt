import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PersonCard } from './PersonCard'
import { PersonDetail } from '../PersonDetail/PersonDetail'

export default {
  title: 'Platforms/Web/Views/Person/Card',
  component: PersonCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="card" View={PersonCard} Detail={PersonDetail} />
)
