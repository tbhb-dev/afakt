import { RecordText } from '@afakt/ui'
import { RunLog } from '../../screens/run-log'
import { SbC41LogsInScreensCheckLines as checkLines } from '@afakt/fixtures'
import { DiffViewer } from '@afakt/ui'
import { FileTree, type TreeFile } from '@afakt/ui'
import { parse } from 'diff2html'
import { SbC36DiffViewerComponentReconnect as reconnect, SbC36DiffViewerComponentExpandedPatch as expandedPatch, SbC36DiffViewerComponentRetry as retry } from '@afakt/fixtures'
import { useLocked } from '@afakt/fixtures'
import React, { useRef, useState } from 'react'
import { Time } from '@afakt/ui'
import { TimesSample as sample } from '@afakt/fixtures'
import { Button } from '@afakt/ui'
import { StatusChip } from '@afakt/ui'
import { Tabs } from '@afakt/ui'
import { DetailBase as base, DetailChecks as checks, DetailCommits as commits, DetailHead as defaultHead, DetailLongTitle as longTitle, DetailTitle as title, type DetailScenario as Scenario } from '@afakt/fixtures'
import '../../planning/screens/issue-detail.css'

const patch = reconnect + retry
const files: TreeFile[] = parse(patch).map(file => ({
  path: file.newName,
  change: { status: 'Modified', added: file.addedLines, deleted: file.deletedLines },
}))

function Changes({ head }: { head: string }) {
  const diff = useRef<HTMLDivElement>(null)
  const [selected, setSelected] = useState(files[0].path)

  function selectFile(path: string) {
    const pane = diff.current!
    const index = files.findIndex(file => file.path === path)
    const target = pane.querySelectorAll<HTMLElement>('.dv-file')[index]
    pane.scrollTop = index === 0 ? 0 : target.offsetTop
    setSelected(path)
  }

  function trackFile() {
    const pane = diff.current!
    const sections = Array.from(pane.querySelectorAll<HTMLElement>('.dv-file'))
    // The final file may be too short to reach the top of the pane.
    const atEnd = Math.ceil(pane.scrollTop + pane.clientHeight) >= pane.scrollHeight
    const index = atEnd ? files.length - 1 :
      sections.findLastIndex(section => section.offsetTop <= Math.ceil(pane.scrollTop))
    setSelected(files[Math.max(index, 0)].path)
  }

  return <>
    <h2>Files</h2>
    <FileTree files={files} selectedPath={selected} onSelect={selectFile} />
    <p><code>sky-route · {base} → {head}</code></p>
    <div ref={diff} onScroll={trackFile} role="region" aria-label="File changes" tabIndex={0}
      style={{ position: 'relative', overflow: 'auto', maxHeight: 'min(36vh, 16lh)' }}>
      <DiffViewer patch={patch} expandedPatch={expandedPatch + retry} />
    </div>
  </>
}

export function PRDetail({ scenario, snapshot }: { scenario: Scenario; snapshot?: {
  head: string; updated: string; merged: boolean; commits: string[][]; checks: string[][]; reviewed: string
} }) {
  const head = snapshot?.head ?? defaultHead
  const results = snapshot?.checks ?? checks
  const locked = useLocked() || !!snapshot
  const early = scenario === 'early'
  const busy = scenario === 'busy'
  const [requested, setRequested] = useState(!!snapshot && early)
  const [rerun, setRerun] = useState(false)
  const [merged, setMerged] = useState(snapshot?.merged ?? false)
  const runs = busy && !snapshot ? [results[3], ...results.filter((_, index) => index !== 3)] : results.slice(0, 3)
  const failure = snapshot ? 'The reconnect test failed.' : '9 of 10 required checks passed.'
  const checksPanel = early ? <p>No results yet. Three required checks are queued.</p> : <>
    <div className="row context">GitHub Actions · Required · <RecordText>Attempt 1</RecordText> <code className="push">{head}</code></div>
    {runs.map((run, index) => {
      const [name, start, duration] = run
      const failed = busy && index === 0
      return <details key={name} open={index === 0}>
        <summary>
          <span className="context"><Time iso={start} /> · <RecordText>{duration}</RecordText></span>
          <strong>{name}</strong> · <span className={failed ? 'warning' : ''}>{failed ? 'Failed' : 'Passed'}</span>
        </summary>
        <RunLog lines={checkLines(run, head, failed)} failed={failed} />
        {failed && !snapshot && <Button disabled={rerun} onClick={() => setRerun(true)}>{rerun ? <RecordText>Attempt 2 requested</RecordText> : 'Request rerun'}</Button>}
      </details>
    })}
  </>
  return (
    <article className="record">
      <div className="row context">
        <code>Factory / sky-route / Pull requests / #418</code>
        <span className="push">Updated <Time iso={snapshot?.updated ?? sample.reviewed} /></span>
      </div>
      <h1>{busy && !snapshot ? longTitle : title}</h1>
      <div className="row">
        <span aria-current={merged ? undefined : "step"}><StatusChip state={merged ? 'Ended' : 'Routine'}>{merged ? 'Merged' : early ? requested ? 'Review' : 'Ready' : busy ? 'Fix' : 'Merge'}</StatusChip></span>
        <code>fix/restore-board · {head} → main · {base}</code>
        <span><RecordText>Author · Run 812</RecordText></span>
        <span className="push reticle"><a href={'?viewMode=story&id=experiences-planning-screens-issue-detail--' + scenario}>Issue <RecordText>SG-192</RecordText></a></span>
      </div>
      <div className="columns">
        <div>
          <Tabs label="Pull request evidence" defaultValue={snapshot ? 'Checks' : 'Changes'} items={{
            Checks: checksPanel,
            Changes: <Changes head={head} />,
            Commits: (snapshot?.commits ?? commits).map(([sha, message, at]) => <div className="entry" key={sha}><code>{sha}</code>{message}<span className="push"><RecordText>{snapshot && sha === head && head !== defaultHead ? 'Run 813' : 'Run 812'}</RecordText> · <Time iso={at} /></span></div>),
          }} />
          <section>
            <h2>Change summary</h2>
            <p>Reopen the last board after a disconnect. Fall back to the default board if the operator lost access.</p>
            <p>Retry opening the board up to five times.</p>
          </section>
        </div>
        <aside>
          <section>
            <h2>Merge readiness</h2>
            <p><StatusChip state={busy ? 'Watch' : early ? 'Unknown' : merged ? 'Ended' : 'Routine'}>
              {merged ? 'Merged into main' : busy ? 'Blocked' : early ? 'Waiting for evidence' : 'Ready to merge'}
            </StatusChip></p>
            <p><RecordText>{busy ? failure + ' Fix the board selection and request another review.' : early ? 'Requires three passing checks and one approval on this head.' : 'All three required checks passed. One independent reviewer approved this head.'}</RecordText></p>
            <p className="context">No conflicts{!locked && ' · Merge permission granted'}</p>
            {!locked && !merged && <div className="row">
              <Button primary disabled={early || busy} onClick={() => setMerged(true)}>Merge PR</Button>
              {(early || busy) && <Button disabled={requested} onClick={() => setRequested(true)}>{requested ? 'Review requested' : 'Request review'}</Button>}
            </div>}
          </section>
          <section>
            <h2>Reviews</h2>
            {requested && <p role="status">Review pending on <code>{head}</code>.</p>}
            {early ? !requested && 'No reviews yet.' : <>
              <div className="entry"><strong><RecordText>Review agent 31</RecordText></strong><span className="push"><Time iso={snapshot?.reviewed ?? sample.reviewed} /></span></div>
              <p><StatusChip state={busy ? 'Watch' : 'Ended'}>{busy ? 'Changes requested' : 'Approved'}</StatusChip> <code>{head}</code></p>
              <p>{busy ? 'Review blocked. The reconnect test still opens the default board.' : 'The access check covers boards removed during a disconnect.'}</p>
              <div className="entry"><strong>Sam Park</strong><span className="push"><Time iso={sample.comment} /></span></div>
              <div className="context">Approved · <code>f419c80</code> · Stale</div>
            </>}
          </section>
        </aside>
      </div>
    </article>
  )
}
