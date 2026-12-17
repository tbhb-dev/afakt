import React from 'react'
import { DesignListRow } from './DesignListRow'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Design/List row',
  component: DesignListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="design" layout="list-row" View={DesignListRow} />
)
