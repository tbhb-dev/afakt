import { RecordText } from '../../../_lib/record-text'
import React, { useState } from 'react'
import { LayoutIcon } from '@radix-ui/react-icons'
import { MacWindow } from '../../../platforms/macos/stories/window'
import { Preview } from '../../../platforms/ios/stories/preview'
import { Button } from '../../../components/button'
import { FileTree } from '../../../components/file-tree'
import { DiffViewer } from '../../../components/diff-viewer'
import { LogViewer } from '../../../components/log-viewer'
import { build } from '../../../_lib/fixtures/sb-c40-log-viewer'
import { files, review, runTitle } from '../../../_lib/fixtures/sb-c43-platform-parity-new-components'
import './native-review.css'

type Props = { state: 'typical' | 'loading' | 'empty' | 'error'; large?: boolean }

function Changes({ state, phone = false }: Props & { phone?: boolean }) {
  const [path, select] = useState<string | undefined>(phone ? undefined : files[0].path)
  const [visible, toggle] = useState(true)
  const file = files.find(item => item.path === path)
  const tree = <FileTree label="Changed files" selectedPath={path} onSelect={select}
    files={state === 'typical' ? files : []} loading={state === 'loading'}
    error={state === 'error' ? 'Could not load changed files. Check the repository connection.' : undefined} />
  const diff = state === 'typical' && file && <DiffViewer key={path} patch={file.patch} />
  if (phone) return file ? <>
    <Button onClick={() => select(undefined)}>‹ Changed files</Button>
    {diff}
  </> : <>
    <div className="eyebrow">Pull request</div>
    <h1>{review}</h1>
    <h2>Changed files</h2>
    {tree}
  </>
  return <>
    <div className="row mac-bar">
      <Button aria-label="Toggle sidebar" aria-pressed={visible} onClick={() => toggle(!visible)}><LayoutIcon /></Button>
      <strong>Pull request / {review}</strong>
    </div>
    <div className="mac-scroll">
      <div className="mac-panes">
        {visible && <aside className="mac-source review-files" aria-label="Source list">
          <h2>Changed files</h2>{tree}
        </aside>}
        <section className="mac-body">{diff || <DiffViewer loading={state === 'loading'}
          error={state === 'error' ? 'Diff unavailable.' : undefined} />}</section>
      </div>
    </div>
  </>
}

function Output({ state }: Props) {
  return <LogViewer lines={state === 'typical' ? build : []} loading={state === 'loading'}
    error={state === 'error' ? 'Could not read the log. Reconnect to the build host.' : undefined} />
}

export function MacReview(props: Props) {
  return <MacWindow size="wide"><Changes {...props} /></MacWindow>
}

export function MacLog(props: Props) {
  return <MacWindow>
    <div className="row mac-bar"><strong><RecordText>{runTitle}</RecordText> / Log</strong></div>
    <div className="mac-scroll"><Output {...props} /></div>
  </MacWindow>
}

export function Phone({ state, large, start, profile }: Props & {
  start: 'Changes' | 'Run' | 'Profile'
  profile: React.ReactNode
}) {
  const [tab, switchTo] = useState(start)
  const [sheet, open] = useState(start === 'Run')
  return <Preview page="shell">
    <div className="phone-review" data-large={large}>
      {sheet ? <section role="dialog" aria-label="Run log" onKeyDown={event => {
        if (event.key === 'Escape') open(false)
      }}>
        <div className="ios-tools"><Button onClick={() => open(false)}>Done</Button></div>
        <h1><RecordText>{runTitle}</RecordText></h1>
        <Output state={state} />
      </section> : <>
        <section key={tab}>
          {tab === 'Changes' && <Changes phone state={state} />}
          {tab === 'Run' && <><h1><RecordText>{runTitle}</RecordText></h1><Button onClick={() => open(true)}>View log</Button></>}
          {tab === 'Profile' && profile}
        </section>
        <div className="ios-tabs" role="navigation" aria-label="Destinations">
          {(['Changes', 'Run', 'Profile'] as const).map(item =>
            <button key={item} aria-current={tab === item ? 'page' : undefined} onClick={() => switchTo(item)}>{item}</button>)}
        </div>
      </>}
    </div>
  </Preview>
}
