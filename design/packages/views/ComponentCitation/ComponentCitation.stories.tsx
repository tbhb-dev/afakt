import React from 'react'
import { ComponentCitation } from './ComponentCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Component/Citation',
  component: ComponentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="citation" View={ComponentCitation} />
)
