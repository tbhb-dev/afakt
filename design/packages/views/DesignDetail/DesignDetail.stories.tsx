import React from 'react'
import { DesignDetail } from './DesignDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Design/Detail',
  component: DesignDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="design" layout="detail" View={DesignDetail} />
)
