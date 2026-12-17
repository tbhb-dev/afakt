import React from 'react'
import { BriefListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Brief/List row',
  component: BriefListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="list-row" View={BriefListRow} />
)
