---
type: RFC Page
title: Evidence and pilots
description: Describes the earlier trials, two pilots and how to choose later agent comparisons.
x-afakt-id: 01mb9qg6kvfgfa7he6t8ng9j21
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T22:56:00Z"
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Evidence and pilots

## Earlier trials

Both trials used the same 15 merged changes and ran each setup once per case. File search alone found 22 of 50 target pages that assembly missed. The other setups found 23 to 26. No setup had a clear lead, and the noisier comparisons could miss a recall difference of about 20 percentage points. The trials scored page lists. Incomplete relevance labels, one run per setup and case, and the choice of output left precision, repeat variation, and finished work open.

## Pilots

**Proposed.** Run both pilots on Linux in this order. Use fresh sessions with the native coding harnesses. Fix the model, harness version, effort, working time, and task within each comparison. Change the tools and supplied context without changing how the harness talks to its provider.

The first pass takes 28 sessions and one repeat of each pilot brings the total to 56. Cap all starts at 60. Use up to four extra sessions to rerun failed starts individually. Repeat a pilot only under the conditions below. An unclear result alone never triggers a repeat.

### Grading agreement

Use one session for each of two independent graders from different providers. Give both the same 30 pages to judge and about 30 finished reviews to assess. Split the reviews between faulty and clean changes as evenly as the material allows. Mix pages from different finders and include known examples of each grade. Shuffle the material and withhold setup labels, source identifiers, and the other grader's answers.

Grade pages as 0 for irrelevant, 1 for useful, and 2 for directly governing or answering the task. For faulty changes, check whether the review identifies the confirmed fault and explains why it matters. Also check its citation when a rule applies. Check for false blocks on clean changes. Compare disagreements and a sample of agreements with the known faults and pages. Agreement alone can reproduce a shared mistake.

Report counts by grade and outcome, exact agreement, linear weighted kappa for page grades, and unweighted kappa for the binary review verdict. For page grades, agreement has weight 1 for equal grades, one half for grades one step apart, and 0 for grades two steps apart. The pilot shows whether the rubric works. Treat agreement rates as rough descriptions of the sample and use the disagreements to find where the rubric needs clearer examples. Revise the rubric and use the one allowed repeat if graders interpret it differently.

### Variation between runs

Choose three changes with confirmed faults and three independently checked clean changes. Run each case twice. In each paired round, the control uses built-in file search alone and the other setup adds current `af kb` to those tools. Shuffle the 24 work sessions and start each in a fresh workspace. Add two sessions for blind grading.

A review passes if it catches the confirmed fault or lets a clean change pass. Count work failures as failed outcomes and record infrastructure failures as missing outcomes. Report each case's results for both setups in both rounds. For each setup, count the cases where its two runs disagree. Count the cases where the setups differ in at least one complete pair. Give the number of cases available for each count. Use the six cases to get a rough picture for planning. Even if the runs agree on all six cases, they may still differ often. Leave statistical estimates to a later trial. Repeat this pilot once if more than one pair remains missing after any retries of failed starts.

### Replay workspaces

Pin each case to the last commit before the original change. Give the agent the knowledge pages and task materials from that point, such as the patch under review. Keep later history, Git remotes, the original review, answers, and grades outside the workspace. Keep `af` and its instructions and skills out of the control so its only search is built-in file search.

On `main`, a local workload has [open public TCP access](../../engineering/architecture/workloads/network-egress.md#in-the-first-iteration). Blocking guest network access while keeping the native harness's mediated provider connection is new work. The second pilot waits for that isolation. The grading pilot and offline check can proceed. Before scoring a replay, check that the network policy blocks shell connections to the public repository and other destinations. Count a failed isolation check as an infrastructure failure.

Grade finished work without setup labels or tool records that reveal the setup. Keep raw outputs and grading evidence private and publish the method and summary findings. Label grades from a model in the report.

## Later comparisons

Start with a question about finished work. Include a control that uses built-in file search alone. Before running, choose the smallest gain that would justify a change and the largest loss the comparison can accept. Use the pilot counts to inform planning. Report paired differences, uncertainty, and the smallest gap the comparison could detect. A bad result keeps the change off by default.

Compare a flat list with a view of the connections for the presentation question in RFC 0025. Hold the pages and task fixed and grade the finished work to see whether showing connections helps.
