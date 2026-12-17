import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { NavigationMenu as R } from 'radix-ui'
import './NavigationMenu.css'
import '../Controls/Controls.css'

export function NavigationMenu({
  groups,
  disabled,
  defaultValue,
}: {
  groups: { label: string; items: string[] }[]
  disabled?: boolean
  defaultValue?: string
}) {
  return (
    <R.Root className="rx-navigation-menu" defaultValue={defaultValue}>
      <R.List className="rx-row">
        {groups.map(({ label, items }) => (
          <R.Item key={label} value={label}>
            <span className="reticle">
              <R.Trigger className="rx-item" disabled={disabled}>
                <RecordText>{label}</RecordText>
              </R.Trigger>
            </span>
            <R.Content className="rx-panel rx-navigation-menu-content">
              {items.map((item) => (
                <span className="reticle" key={item}>
                  <R.Link href={'#' + item} className="rx-item">
                    <RecordText>{item}</RecordText>
                  </R.Link>
                </span>
              ))}
            </R.Content>
          </R.Item>
        ))}
      </R.List>
    </R.Root>
  )
}
