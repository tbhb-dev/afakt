import React from 'react'
import { BriefListRow } from './BriefListRow'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Brief/List row',
  component: BriefListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="list-row" View={BriefListRow} />
)
