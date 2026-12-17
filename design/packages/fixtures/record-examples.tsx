import React from 'react'
import './record-examples.css'
import { AppShell } from '@afakt/ui'
import { records } from './sb-c03-views'
import type { ObjectViewLayout as Layout, ObjectViewViewProps as ViewProps } from '@afakt/ui'

export function RecordExamples({ object, layout, View }: {
  object: keyof typeof records
  layout: Layout
  View: React.ComponentType<ViewProps>
}) {
  const current = ['credential', 'deployment', 'environment', 'configuration'].includes(object)
    ? 'Hosts' : object === 'component' ? 'Catalog' : object === 'commit' ? 'Pull requests' : 'Issues'
  return <AppShell defaultCurrent={current} showHeading={false}>
    <div className="ov-examples record-examples" data-layout={layout}>
      <h1>{records[object][0].kind} <span> / {layout.replaceAll('-', ' ')}</span></h1>
      <div className="ov-gallery">
        {records[object].map((record, index) =>
          <View key={record.id} record={record} authorized={record.mark !== 'Unknown'}
            selected={layout === 'list-row' && index === 0} />
        )}
      </div>
    </div>
  </AppShell>
}
