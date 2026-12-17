import { RecordText } from '../../../_lib/record-text'
import React from 'react'
import { componentReleases, type ReleaseState } from '../../../_lib/fixtures/sb-c45-component-releases'
import { Time } from '../../../_lib/time'
import { HashButton } from '../../../components/button'
import { StatusChip } from '../../../components/status-chip'
import '../../../_lib/disabled.css'
import './component-releases.css'

const deployments = '?viewMode=story&id=experiences-products-screens-environments-and-deployments--baking'

export function ComponentReleases({ state, releases = componentReleases(state) }: { state: ReleaseState; releases?: ReturnType<typeof componentReleases> }) {
  return <div className="pd-screen">
    <header>
      <div className="eyebrow">Products / Factory</div>
      <h1>Releases and versions</h1>
      <span>Each merge to <code>main</code> releases the components it changes.</span>
    </header>
    {state === 'Empty' ? <section className="pd-panel" role="status">
      No releases yet. Merge a component change to create its first tag.
    </section> : releases.map(({ name, rows }) =>
      <section className="pd-panel component-releases" key={name} aria-label={name}>
        <h2>factory/{name}</h2>
        {rows.map(({ version, at, notes, env, stage, digest, compose }) => {
          const tag = 'factory/' + name + '/' + version
          const retry = stage === 'Retry'
          const failed = stage === 'Failed'
          const uploaded = digest && !retry
          return <article key={tag} aria-label={tag}>
            <div className="pd-line">
              <strong><RecordText>{version}</RecordText></strong>
              <code>{tag}</code>
              <Time iso={at} date />
              <StatusChip state={failed || retry ? 'Watch' : uploaded ? 'Ended' : 'Routine'}>
                {failed ? 'Public pull failed' : retry ? 'Retrying attestation' : stage === 'Building'
                  ? 'Building image' : uploaded ? 'Public pull passed' : 'Superseded'}
              </StatusChip>
            </div>
            <dl>
              <div><dt>Merged PRs since the last tag</dt>
                {notes.map(note => <dd key={note}><RecordText>{note}</RecordText></dd>)}
              </div>
              <div><dt>Image digest</dt><dd>{digest
                ? <HashButton value={digest} label={tag + ' digest'} />
                : stage === 'Building' ? 'Pending' : 'No image'}</dd></div>
              <div><dt>Attestation</dt><dd>{uploaded ? 'Verified' : retry ? 'Retrying' : stage === 'Building' ? 'Pending' : 'Skipped'}</dd></div>
              <div><dt>Deployment</dt><dd><a href={deployments}>{env}</a></dd></div>
            </dl>
            {stage === 'Building' && <strong>The release App wrote the tag. The image job is building from <RecordText>{tag}</RecordText>.</strong>}
            {retry && <strong><RecordText>The transparency log returned HTTP 503. The job will retry before it uploads the manifest.</RecordText></strong>}
            {failed && <strong><RecordText>The registry returned HTTP 403 without credentials. Check public access before deployment.</RecordText></strong>}
            {stage === 'Legacy' && <strong><RecordText>This tag predates the Compose file. The follow-up tag factory/web/v0.8.9 includes it.</RecordText></strong>}
            {uploaded && <details>
              <summary>release-image.json</summary>
              <code>{JSON.stringify({ digest, composeHash: compose }, null, 2)}</code>
            </details>}
          </article>
        })}
      </section>)}
  </div>
}
