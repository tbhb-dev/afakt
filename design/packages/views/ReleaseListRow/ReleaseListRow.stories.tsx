import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReleaseListRow } from './ReleaseListRow'
import { ReleaseDetail } from '../ReleaseDetail/ReleaseDetail'

export default {
  title: 'Platforms/Web/Views/Release/List row',
  component: ReleaseListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="list-row" View={ReleaseListRow} Detail={ReleaseDetail} />
)
