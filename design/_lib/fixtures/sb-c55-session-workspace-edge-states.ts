const approval = [
  'Prepare the board fix for production.',
  'The staging checks passed. Approve the production rollout?',
]
export const turns = {
  fresh: [],
  approval,
  stopped: approval,
  restricted: ['Can you link the access review?', 'I attached the review to this session.'],
  failed: ['Build the reconnect fix.', 'The build failed. The board opened before the membership check finished.'],
  long: [
    'What happens if I lose the connection?', 'The board freezes until the socket reconnects.',
    'Do I keep my seat?', 'Yes. The server holds it for two minutes.',
    'What about the moves I missed?', 'The client requests moves since your last confirmed turn.',
    'Can it miss a move during that request?', 'Yes, if the subscription starts after the response.',
    'Subscribe first.', 'I’ll buffer incoming moves while the history loads.',
    'How do we spot duplicates?', 'Each move has a sequence number within the game.',
    'What if I switch games?', 'I’ll clear the buffer and start with the new game’s snapshot.',
    'Could the old response still arrive?', 'Yes. I’ll discard responses from earlier connections.',
    'Test that with a slow network.', 'A delayed response arrived after the switch. The new board stayed intact.',
    'Try two quick reconnects.', 'Only the second connection updated the board.',
    'What if the history has expired?', 'The server returns a fresh snapshot.',
    'Does that include the turn clock?', 'It includes the deadline. The client calculates the remaining time.',
    'Keep the clock hidden until then.', 'I’ll show it once the snapshot arrives.',
    'Can a spectator reconnect too?', 'Yes. Spectators see the board without move controls.',
    'What if someone revoked their access?', 'The client still shows the cached board briefly.',
    'Clear it as soon as the socket drops.', 'I’ll wait for membership confirmation before drawing any pieces.',
    'Try a revoked account again.', 'The board stayed hidden and the game picker opened.',
    'Do we tell them why?', 'The picker says the game is unavailable.',
    'Check keyboard focus there.', 'Focus moves to the first available game.',
    'And if there are no games?', 'Focus moves to Create game. The empty list has a short explanation.',
    'Which case should we cover next?', 'I’d test a player who loses access while a move is pending.',
  ],
}
export const change = {
  kind: 'Change', id: 'CHG-284', title: 'Deploy board recovery to production',
  evidence: 'Promote web 3.8.2 to prd. Verify reconnects with a revoked membership. Restore 3.8.1 if the board appears.',
}
export const cachedChange = {
  ...change, title: 'Deploy board recovery to prd',
  evidence: 'Promote web 3.8.2 to prd. Restore 3.8.1 if verification fails.',
}
export const run = {
  kind: 'Run', id: 'RUN-5831', title: 'Board recovery tests',
  evidence: 'The revoked membership test expected the game picker but found a board. Wait for the membership response before restoring the board, then rebuild.',
}
