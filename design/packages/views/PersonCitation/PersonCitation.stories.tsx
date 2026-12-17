import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PersonCitation } from './PersonCitation'
import { PersonDetail } from '../PersonDetail/PersonDetail'

export default {
  title: 'Platforms/Web/Views/Person/Citation',
  component: PersonCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="citation" View={PersonCitation} Detail={PersonDetail} />
)
