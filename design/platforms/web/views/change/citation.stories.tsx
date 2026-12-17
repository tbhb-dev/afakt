import React from 'react'
import { ChangeCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Change/Citation',
  component: ChangeCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="citation" View={ChangeCitation} />
)
