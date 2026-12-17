import React from 'react'
import { BuildDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Build/Detail',
  component: BuildDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="detail" View={BuildDetail} />
)
