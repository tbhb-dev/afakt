import React from 'react'
import { BriefCitation } from './BriefCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Brief/Citation',
  component: BriefCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="citation" View={BriefCitation} />
)
