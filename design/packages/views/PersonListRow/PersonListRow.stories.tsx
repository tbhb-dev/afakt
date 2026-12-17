import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PersonListRow } from './PersonListRow'
import { PersonDetail } from '../PersonDetail/PersonDetail'

export default {
  title: 'Platforms/Web/Views/Person/List row',
  component: PersonListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="person" view="list-row" View={PersonListRow} Detail={PersonDetail} />
)
