import React, { useState } from 'react'
import { ArrowUpIcon, ReaderIcon } from '@radix-ui/react-icons'
import { SessionWindow } from '../../../platforms/macos/stories/session-window'
import { Sheet } from '../../../patterns/interaction-patterns'

export function SessionFrame({ device, title, tools, children }: React.PropsWithChildren<{
  device?: 'mac' | 'phone' | 'tablet'
  title: string
  tools: React.ReactNode
}>) {
  if (!device) return <>
    <div className="signal">Intent / Session workspace / Sky Route</div>
    <div className="row"><h1>{title}</h1>{tools}</div>
    {children}
  </>
  const body = <main>{children}</main>
  if (device === 'mac') return <SessionWindow title={title} tools={tools}>{body}</SessionWindow>
  return <>
    <header><h1>{title}</h1>{tools}</header>
    {body}
  </>
}

export function LinkedButton({ children, ...props }: React.ComponentProps<'button'>) {
  return <button {...props} className="linked-tool"><ReaderIcon aria-hidden />{children}</button>
}

export function LinkedSheet({ children, cancel, close }: React.PropsWithChildren<{ cancel: string; close: () => void }>) {
  const [large, resize] = useState(false)
  return <Sheet title="Linked" cancel={cancel} close={close}>
    <button className="detent" aria-expanded={large} onClick={() => resize(!large)}>
      {large ? 'Show less' : 'Show more'}
    </button>
    {children}
  </Sheet>
}

export function NativeComposer({ label, send }: { label: string; send: (text: string) => void }) {
  const [draft, edit] = useState('')
  return <form className="native-reply" onSubmit={event => {
    event.preventDefault()
    if (!draft.trim()) return
    send(draft)
    edit('')
  }}>
    <input aria-label={label} placeholder={label} value={draft} onChange={e => edit(e.target.value)} />
    <button disabled={!draft.trim()} aria-label="Send"><ArrowUpIcon /></button>
  </form>
}
