---
type: Fault
title: A Windows session refuses the link to the current version
description: In a session of Windows' own SSH server, nothing starts through a junction that was made without administrator's rights.
x-afakt-id: 01mb561s67f1mrhea33v6fnkne
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T04:40:00Z"
x-afakt-fault-step: link-commands
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/platform/osdrivers/programs/programs_windows_test.go#TestExplain"
    shows: stand-in
  - test: "internal/modules/afaktdistrib/internal/adapters/installation/installation_test.go#TestCommandsInPlace"
    shows: stand-in
  - test: "internal/modules/afaktdistrib/internal/adapters/installation/installation_test.go#TestLinkedHereExplains"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/updater.yaml]
x-afakt-code:
  - file: internal/platform/osdrivers/programs/programs_windows.go
    names: [Explain, Point]
  - file: internal/modules/afaktdistrib/internal/adapters/installation/links.go
    names: [startThroughLink, LinkedHere]
---

# A Windows session refuses the link to the current version

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Updater](../../../../../systems/updater.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

On Windows, `afaktup-next` points a junction at the current version. A junction is a link to a folder, and any account can make one. People type the programs in that link. You can't get `afaktup-next` from a release yet.

## Effect

It happens with a junction from an account without administrator's rights. In a session of Windows' own SSH server, which lets someone set up a computer from far away, nobody can start a program through it. Try it, and you get an error. Neither `afakt` nor `afaktup` starts there by its name. At the screen and in a scheduled task, junctions of both kinds work. An account without administrator's rights can't make the scheduled task that runs with nobody signed in. Windows answers `Access is denied` when such an account tries. Severity is 2, because work in that session stops until a person acts, and nobody loses any.

## Cause

Windows guards the session against redirection: it follows only junctions that an administrator made. A trial on 2026-12-25 on a real Windows computer showed this with plain junctions, without `afaktup-next`. An administrator's junction worked over SSH.

On 2026-12-31, `afaktup-next install` of a release ended with this error on a Windows computer, over SSH, from an account without administrator's rights. No test has a session that refuses, and the tests pass in the system's error number instead. Probability is 2, a guess.

## Prevention

None.

## Detection

`afaktup-next install` fails with `start afakt through its link`, and the system's text `untrusted mount point`, followed by `this session follows no junction that was made without administrator's rights`. A later `afaktup-next install` or `afaktup-next update` in such a session fails with the same text when it looks where the link leads. Typing `afakt` gives Windows' own message about an untrusted mount point.

## Handling

### What afakt does

After the trial of a new version, `afaktup-next install` starts `afakt` through the link, and reports a session that refuses it. The versions that it installed stay.

### What to do

At the screen, `afakt` works. Do nothing.

Over SSH, you can start a program from its version's own folder, `%LOCALAPPDATA%\Programs\afakt-next\versions\VERSION\`, where `VERSION` is the installed version. On 2026-12-31, `afakt.exe --version` printed its version from there. Nobody has tried another command that way.

To start `afakt` by its name over SSH, your account needs administrator's rights. Each account has its own installation. Another account's install doesn't help you.

An install makes two junctions, `current` and `updater`. Delete both, or the next install fails at the one that stays. These steps leave the versions alone:

```text
cmd /c rmdir "%LOCALAPPDATA%\Programs\afakt-next\current"
cmd /c rmdir "%LOCALAPPDATA%\Programs\afakt-next\updater"
```

Then run `afaktup-next install` in an administrator's session. The error message names `afaktup install`, but until the switch only `afaktup-next` can do this.

Nobody has tried these steps with `afaktup-next`.

### Not built yet

Nobody has decided whether there should be another way, and whether an update without administrator's rights turns a junction back into one that SSH refuses. Nobody has tried that.
