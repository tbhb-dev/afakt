import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { IssueCitation } from './IssueCitation'
import { IssueDetail } from '../IssueDetail/IssueDetail'

export default {
  title: 'Platforms/Web/Views/Issue/Citation',
  component: IssueCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="citation" View={IssueCitation} Detail={IssueDetail} />
)
