import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReleaseDetail } from './ReleaseDetail'

export default {
  title: 'Platforms/Web/Views/Release/Detail',
  component: ReleaseDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="detail" View={ReleaseDetail} Detail={ReleaseDetail} />
)
