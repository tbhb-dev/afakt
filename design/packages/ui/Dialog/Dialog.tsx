import React from 'react'
import { Dialog as D } from 'radix-ui'
import { Button } from '../Button/Button'
import './Dialog.css'
export function Dialog({
  trigger,
  title,
  description,
  children,
  defaultOpen = false,
}: {
  trigger: React.ReactElement
  title: string
  description: string
  children?: React.ReactNode
  defaultOpen?: boolean
}) {
  return (
    <D.Root defaultOpen={defaultOpen}>
      <D.Trigger asChild>{trigger}</D.Trigger>
      <D.Portal>
        <D.Overlay className="shade" />
        <D.Content className="dialog">
          <D.Title>{title}</D.Title>
          <D.Description className="muted">{description}</D.Description>
          {children}
          <D.Close asChild>
            <Button>Close</Button>
          </D.Close>
        </D.Content>
      </D.Portal>
    </D.Root>
  )
}
