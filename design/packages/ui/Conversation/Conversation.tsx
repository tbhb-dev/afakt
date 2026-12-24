import { RecordText } from '../RecordText/RecordText'
import React, { useState } from 'react'
import { Button } from '../Button/Button'
export function Composer({
  value, onDraft, readOnly,
  send,
  busy = false,
  label = 'Message',
}: {
  value?: string
  onDraft?: (text: string) => void
  readOnly?: boolean
  send: (text: string) => void
  busy?: boolean
  label?: string
}) {
  const [local, update] = useState('')
  const draft = value ?? local
  const set = onDraft ?? update
  return (
    <form
      className="compose stack"
      onSubmit={(e) => {
        e.preventDefault()
        if (!readOnly && !busy && draft.trim()) {
          send(draft)
          set('')
        }
      }}
    >
      <label>
        {label}
        <span className="reticle">
          <textarea
            readOnly={readOnly}
            rows={2}
            value={draft}
            onChange={(e) => set(e.target.value)}
            onKeyDown={(e) => {
              if (
                e.key === 'Enter' &&
                !e.shiftKey &&
                !e.nativeEvent.isComposing &&
                e.keyCode !== 229
              ) {
                e.preventDefault()
                e.currentTarget.form?.requestSubmit()
              }
            }}
          />
        </span>
      </label>
      <div className="row">
        <Button primary disabled={readOnly || busy || !draft.trim()}>
          Send
        </Button>
        <small>Shift + Enter for a new line</small>
      </div>
    </form>
  )
}

export function Message({ speaker, children }: React.PropsWithChildren<{ speaker: string }>) {
  return <p><strong>{speaker}</strong> · {React.Children.map(children, child => <RecordText>{child}</RecordText>)}</p>
}

export function ContactCard({ kind, id, title, children, inspect }: React.PropsWithChildren<{
  kind: string
  id: string
  title: string
  inspect: (source: HTMLElement) => void
}>) {
  return <article className="cell rx-stack">
    <span className="signal">{kind} · <RecordText>{id}</RecordText></span>
    <strong><RecordText>{title}</RecordText></strong>
    <div className="row">
      {children}
      <Button aria-label={'Inspect evidence for ' + id} onClick={e => inspect(e.currentTarget)}>Inspect evidence</Button>
    </div>
  </article>
}

export function showLatest(stream: HTMLElement) {
  stream.scrollTop = stream.scrollHeight
  document.fonts.ready.then(() => {
    stream.scrollTop = stream.scrollHeight
  })
}
