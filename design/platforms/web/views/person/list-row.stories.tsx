import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PersonListRow } from './list-row'
import { PersonDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Person/List row',
  component: PersonListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="list-row" View={PersonListRow} Detail={PersonDetail} />
)
