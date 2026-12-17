import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PersonCitation } from './citation'
import { PersonDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Person/Citation',
  component: PersonCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="citation" View={PersonCitation} Detail={PersonDetail} />
)
