import { Button, CopyIdButton } from '@afakt/ui'
import { useState } from 'react'

type Props = {
  issue: { id: string; title: string; url: string }
  onSubmit: () => Promise<void>
  onCancel: () => void
}

export default function DraftActions({ issue, onSubmit, onCancel }: Props) {
  const [submitting, setSubmitting] = useState(false)

  async function submit() {
    setSubmitting(true)
    try {
      await onSubmit()
    } catch {
      // The button returns to normal, so the editor can submit again.
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="row">
      <Button primary disabled={submitting} aria-busy={submitting} onClick={submit}>
        {submitting ? 'Submitting' : 'Submit'} <code>{issue.id}</code>
        {submitting && '…'}
      </Button>
      <Button onClick={onCancel}>Discard draft</Button>
      <CopyIdButton value={issue.id} label={`issue ${issue.title}`} />
      <Button asChild className="issue-title">
        <a href={issue.url}>{issue.title}</a>
      </Button>
    </div>
  )
}
