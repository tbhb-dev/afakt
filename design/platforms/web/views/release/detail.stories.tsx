import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReleaseDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Release/Detail',
  component: ReleaseDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="detail" View={ReleaseDetail} Detail={ReleaseDetail} />
)
