import React from 'react'
import { BuildCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Build/Citation',
  component: BuildCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="citation" View={BuildCitation} />
)
