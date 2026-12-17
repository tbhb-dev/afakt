import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReleaseListRow } from './list-row'
import { ReleaseDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Release/List row',
  component: ReleaseListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="list-row" View={ReleaseListRow} Detail={ReleaseDetail} />
)
