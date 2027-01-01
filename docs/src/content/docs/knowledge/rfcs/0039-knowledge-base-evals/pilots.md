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

Both trials used the same 15 merged changes and held the coding harness, model, and time limit fixed. One session per case in each setup listed pages that applied to the work. Setups in the first trial supplied starting pages for link and text search, access to `af kb`, or the full output of `af kb assemble` in the prompt. File search alone joined as the control in the second trial, without `af` or supplied pages. Its harness lacked a separate search tool, so the control used a file reader and a shell restricted to search and directory listing. Every setup started with the same links in page metadata.

The control found 22 of the 50 target pages missed by assembly. Links and text search found 23. The counts for `af kb` and full assembly in the prompt were 24 and 26. Each comparison with the control gave an interval that included zero when the analysis drew whole cases with replacement. Spread in the paired per-case recall scores put the detectable difference at about 20 percentage points for the noisier comparisons. That estimate applies to page recall in these cases. With one session per case in each setup, the trials can't estimate how the same case scores on repeat runs.

Known targets covered part of the relevant set. An informal assessment found useful pages among the results outside the target lists, so the trials can't establish precision. Page lists were the scored output. Text search inside `af` and semantic search still need tests.

### Evidence from other work

ContextBench found a gap between code agents explored and the context used in their patches. That supports checking precision during retrieval and measuring finished work separately. The study measured code repair. [ContextBench](https://arxiv.org/abs/2602.05892)

A vendor study on framework API tasks found that a compact documentation index in the prompt did well. An independent study of repository context files across coding tasks didn't find a general gain in task success. A comparison with a small index could tell whether that setup helps on afakt's tasks. [Vercel's study](https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals) and [Evaluating AGENTS.md](https://arxiv.org/abs/2602.11988)

An audit of question-answering benchmarks varied the evidence available to a fixed reader, up to supplying the right passages. It motivates checking whether better evidence could help before interpreting a small gap as parity. Its outcome was question answering. [Evidence-Ladder audit](https://arxiv.org/abs/2612.35738)

## Pilots

**Proposed.** Run both pilots on Linux in this order. Use fresh sessions with the native coding harnesses. Fix the model, harness version, effort, working time, and task within each comparison. Change the tools and supplied context without changing how the harness talks to its provider.

### Grading agreement

Use one session for each of two independent graders from different providers. Give both the same 30 pages to judge and about 30 finished reviews to assess. Split the reviews between faulty and clean changes as evenly as the material allows. Mix pages from different finders and include known examples of each grade. Shuffle the material and withhold setup labels, source identifiers, and the other grader's answers.

Grade pages as 0 for irrelevant, 1 for useful, and 2 for directly governing or answering the task. For faulty changes, check whether the review identifies the confirmed fault and explains why it matters. Also check its citation when a rule applies. Check for false blocks on clean changes. Compare disagreements and a sample of agreements with the known faults and pages. Agreement alone can reproduce a shared mistake.

Report counts by grade and outcome, exact agreement, linear weighted kappa for page grades, and unweighted kappa for the binary review verdict. For page grades, agreement has weight 1 for equal grades, one half for grades one step apart, and 0 for grades two steps apart. The pilot shows whether the rubric works. Treat agreement rates as rough descriptions of the sample and use the disagreements to find where the rubric needs clearer examples. Revise the rubric and use the one allowed repeat if graders interpret it differently.

### Variation between runs

Take three changes with confirmed faults and three independently checked clean changes. Pair built-in file search alone with the same tools plus current `af kb` on each case. Run each setup twice in a fresh workspace, in shuffled order. This takes 24 work sessions and two more sessions for blind grading. Count work failures as failed outcomes. Record infrastructure failures and missing pairs.

A review scores one if it catches the confirmed fault or lets a clean change pass. Other outcomes score zero. Subtract the control score from the `af kb` score within each case and round. Pairing accounts for differences in task difficulty. Estimate run variation as the average variance of the two differences within each case. Estimate case variation as the variance of the case averages minus half the run variation to account for repeat noise in those averages. More variation between cases calls for more cases. More variation within cases calls for more repeats. Draw whole cases with replacement to compute a 95% interval for the difference between those two variance estimates. Call the pilot inconclusive if any case lacks two complete pairs or if the interval includes zero. Use the one allowed repeat if needed.

### Replay workspaces

Pin each case to the last commit before the original change. Give the agent the knowledge pages and task materials from that point, such as the patch under review. Keep later history, Git remotes, the original review, answers, and grades outside the workspace. Keep `af` and its instructions and skills out of the control so its only search is built-in file search.

Give each work session an isolated guest. Deny guest network access, including from the shell, and allow model traffic only through the native harness's mediated provider connection. Before scoring a replay, check that the network policy blocks shell connections to the public repository and other destinations. Count a failed isolation check as an infrastructure failure.

Grade finished work without setup labels or tool records that reveal the setup. Keep raw outputs and grading evidence private and publish the method and summary findings. Label grades from a model in the report.

## Later comparisons

Start with a question about finished work. Include a control that uses built-in file search alone. Before running, choose the smallest gain that would justify a change and the largest loss the comparison can accept. Use the pilot's spread to size the trial. Report paired differences, uncertainty, and the smallest gap the comparison could detect. A bad result keeps the change off by default.

Compare a flat list with a view of the connections for the presentation question in RFC 0025. Hold the pages and task fixed and grade the finished work to see whether showing connections helps.
