import React from 'react'
import { ComponentCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Component/Citation',
  component: ComponentCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="citation" View={ComponentCitation} />
)
