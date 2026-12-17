import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Menubar as R } from 'radix-ui'
import './Menubar.css'
import '../Controls/Controls.css'

export function Menubar({
  groups,
  disabled,
  defaultValue,
}: {
  groups: { label: string; items: string[] }[]
  disabled?: boolean
  defaultValue?: string
}) {
  return (
    <R.Root className="rx-menubar" defaultValue={defaultValue}>
      {groups.map(({ label, items }) => (
        <R.Menu key={label} value={label}>
          <span className="reticle">
            <R.Trigger className="rx-item" disabled={disabled}>
              <RecordText>{label}</RecordText>
            </R.Trigger>
          </span>
          <R.Content className="rx-panel rx-menubar-content">
            {items.map((item) => (
              <span className="reticle" key={item}>
                <R.Item className="rx-item">
                  <RecordText>{item}</RecordText>
                </R.Item>
              </span>
            ))}
          </R.Content>
        </R.Menu>
      ))}
    </R.Root>
  )
}
