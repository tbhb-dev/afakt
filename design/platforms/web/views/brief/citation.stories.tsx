import React from 'react'
import { BriefCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Brief/Citation',
  component: BriefCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="citation" View={BriefCitation} />
)
