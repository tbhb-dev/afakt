import React from 'react'
import { DesignCitation } from './DesignCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Design/Citation',
  component: DesignCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="design" layout="citation" View={DesignCitation} />
)
