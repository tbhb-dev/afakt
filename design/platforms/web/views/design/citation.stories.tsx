import React from 'react'
import { DesignCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Design/Citation',
  component: DesignCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="design" layout="citation" View={DesignCitation} />
)
