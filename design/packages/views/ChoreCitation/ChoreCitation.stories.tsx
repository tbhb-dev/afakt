import React from 'react'
import { ChoreCitation } from './ChoreCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Chore/Citation',
  component: ChoreCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="citation" View={ChoreCitation} />
)
