import React from 'react'
import { BriefDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Brief/Detail',
  component: BriefDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="detail" View={BriefDetail} />
)
