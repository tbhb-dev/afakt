import React from 'react'
import { DesignDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Design/Detail',
  component: DesignDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="design" layout="detail" View={DesignDetail} />
)
