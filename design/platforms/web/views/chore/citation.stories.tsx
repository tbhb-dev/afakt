import React from 'react'
import { ChoreCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Chore/Citation',
  component: ChoreCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="citation" View={ChoreCitation} />
)
