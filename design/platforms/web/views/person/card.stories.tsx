import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PersonCard } from './card'
import { PersonDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Person/Card',
  component: PersonCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="card" View={PersonCard} Detail={PersonDetail} />
)
