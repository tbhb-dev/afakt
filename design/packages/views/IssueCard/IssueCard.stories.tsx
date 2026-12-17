import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { IssueCard } from './IssueCard'
import { IssueDetail } from '../IssueDetail/IssueDetail'

export default {
  title: 'Platforms/Web/Views/Issue/Card',
  component: IssueCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="card" View={IssueCard} Detail={IssueDetail} />
)
