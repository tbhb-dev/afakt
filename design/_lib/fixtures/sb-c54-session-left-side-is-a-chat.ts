type Reply = [text: string, record?: number, title?: string]
type Exchange = [request: string, ...replies: Reply[]]

const publish: Exchange = ['Publish the web release.', ['I verified the signature and published the image.', 0, 'Web · board recovery']]
const test: Exchange = ['Deploy it to dqt.', ['I deployed the signed image. Let it bake before promotion.', 0, 'Reconnect test environment']]
export const exchanges: Record<string, Exchange> = {
  Session: ['After reconnecting, reopen my last board only if I still have access.'],
  Proposal: ['', ['You asked to “reopen my last board only if I still have access.” I’ll check membership first and test revoked access. Does that cover it?', 0, 'Restore a board safely']],
  Members: ['Yes. File both issues.', ['I filed the board fix.', 1, 'Restore selection after reconnect'], ['I also filed the regression test.', 2, 'Cover revoked membership']],
  Backlog: ['Track the missing board after reconnect.', ['I filed the defect. Can I reproduce it on board 17?', 0, 'Restore selection after reconnect']],
  Todo: ['Yes, verify it.', ['I reproduced it. SG-191 needs to merge before I can build.']],
  Ready: ['I merged SG-191. Can you build now?', ['Yes. Ready to start?']],
  Build: ['Start the build.', ['I started the web build with the membership check.', 1, 'Board recovery and access tests']],
  Opened: ['Open a pull request.', ['I opened the change for review. The reconnect tests passed.', 2, 'Check access before restoring selection']],
  Blocked: ['Wait for the access response before restoring the board.', ['I’ll need a new build to cover that race.']],
  Fixed: ['Run the fix.', ['I pushed the fix. Please review the new commit.', 0, 'Wait for the membership response']],
  Approved: ['I approve this commit.'],
  Reapproved: ['I approve the updated commit.'],
  Merged: ['Merge it.', ['I merged the reviewed commit. Ready to publish?']],
  Release: publish, Published: publish, Dqt: test, Deployment: test,
  Production: ['Promote after the bake.', ['The new version is live. Please verify board access.', 1, 'Production · board recovery']],
  Prd: ['Promote and verify production.', ['All targets match the signed image. Can I close the issue?', 1, 'Production · board recovery']],
  Live: ['Verify the live version.', ['All targets match. Revoked members see the board picker. Close both issues?']],
  Done: ['Close the work.', ['I closed the work.']],
  Alarm: ['', ['Only 24 minutes of disk life remain on worker-b. Drain new builds now?', 0, 'Disk reserve on worker-b']],
  Degraded: ['Drain new builds.', ['I stopped new builds on that host. Open an incident?']],
  Incident: ['Open the incident.', ['I linked the disk alarm. Can I replay the export without staging?', 0, 'Journal reserve investigation']],
  Diagnosis: ['Yes, isolate the fault.', ['Skipping the staging copy restored 42 minutes of disk life. I filed a fix.', 1, 'Account for staging space']],
  Cleared: ['Has the alarm cleared?', ['Yes. Keep the drain until we verify the fix.']],
  Report: ['What evidence do we need?', ['Replay independently and compare disk life under the same load.']],
  Verified: ['Verify the correction.', ['The replay failed before the fix and passed afterward. Check the exit criteria?']],
  Nominal: ['Check the exit criteria.', ['The supervisor released the epoch 84 drain. Builds can resume.']],
  Stuck: ['', ['The same finding survived three revisions. Escalated to Alex for triage. Keep the drain in place.', 0, 'Correct staging estimates']],
}
export const correction: Exchange = ['Build and merge the fix.', ['I ran the staging tests.', 0, 'Export staging checks'], ['I opened and merged the reviewed fix.', 1, 'Include staging bytes in the reserve']]
export const replay = {
  request: 'Can you track the missing route after reconnect?',
  issue: 'I linked the route issue to this replay.',
  check: 'Can we ship the navigation fix?',
  blocked: 'The receiver timed out. Can you check the trace before we retry?',
  alarm: 'Route updates stopped. Switch to the standby receiver?',
}
