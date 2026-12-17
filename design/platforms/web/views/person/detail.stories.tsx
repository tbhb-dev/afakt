import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PersonDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Person/Detail',
  component: PersonDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="detail" View={PersonDetail} Detail={PersonDetail} />
)
