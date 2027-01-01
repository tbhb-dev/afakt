---
type: RFC Page
title: Evaluation harness
description: Reports two agent trials, proposes small pilots, then specifies the model-free Bazel test, the agent suite, comparisons of graph forms and tracing, grading, sample sizes, cost, and governance.
x-afakt-id: 01mb75ev1repzrb3f38hq2by1j
generated:
  by: antigravity/gemini-4-neon
  at: "2026-12-31T23:15:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T23:15:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      effort: high
      at: "2027-01-01T00:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [knowledge-base, search, evals]
sidebar: {label: Evaluation harness, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Evaluation harness

**Decided.** A standing evaluation harness measures the knowledge base, with a clear process around it. Agent comparisons include a control with built-in search only and no `af`, and gains in design, planning, or review count as a win even when finished code only breaks even.

The operator also **decided** how to run it:

- In the real evaluation, agents use the models that do afakt's work, through their coding harnesses and not through a provider's raw API. Each coding harness brings its own system prompt and tools, which a measurement has to include.
- Only small pilots run at this stage, to get the method right. Anything broader waits for the operator.

The evaluation harness has two tiers: a fast deterministic Go test in Bazel on every code change, and a scheduled agent suite that measures end-to-end work. The suite is for after the pilots.

## Agent trials

Both trials have ended. Each took the same 15 merged pull requests, with the same harness, model, and time limit, and one session for each pair of pull request and setup. Agents listed the pages that bind the work. Both trials scored those lists against the same targets. The main one is the 50 pages that reviewing agents had used and that `af kb assemble` leaves out. The other is the 130 pages that it calls binding.

The first trial compared three setups, whose agents started from the issue, the touched folders, and up to three pages. The second added a control. Its agents had no `af` and no starting pages. They could read files, and run one `rg`, `grep`, `find`, or `ls` at a time, and a hook refused everything else.

| Setup | Found of the 50 pages that `af kb assemble` leaves out | Difference to the control, 95% interval | Found of the 130 pages that it calls binding |
| --- | --- | --- | --- |
| Control: text search and file reader only | 22 | | 95 |
| Links and grep, without `af` | 23 | -7 to +15 points | 96 |
| `af kb` | 24 | -13 to +18 points | 95 |
| Full output of `af kb assemble` in the prompt | 26 | -3 to +19 points | already in the prompt |

Because pages of one case aren't independent, each interval comes from drawing whole cases again and again. No setup found measurably more of the 50 pages than the control. That doesn't rank them either way, because with 15 cases a difference of about 20 points could [hide](#sample-size-and-statistical-arithmetic). Among the first trial's setups, the difference between 23 and 24 lies between -16 and +13 points, and the one between 23 and 26 between -9 and +16.

The tools did save work. The control opened about 98 pages a session against 67 to 69 in the other setups, and used about 330,000 new input tokens against 255,000 to 270,000. Both differences are larger than the noise. Part of the difference in pages comes from how they're counted, because the other setups also read pages with scripts, which don't count as opened. Time didn't differ measurably.

The 50 pages split by the kind of issue that each case linked:

| Setup | With an issue about the task (28 pages) | With a broad epic as the issue (22 pages) |
| --- | --- | --- |
| Control: text search and file reader only | 22 | 0 |
| Links and grep, without `af` | 22 | 1 |
| `af kb` | 19 | 5 |
| Full output of `af kb assemble` in the prompt | 22 | 4 |

Every setup did far better where the issue was about the task. Only three cases had a broad epic, which is too few to say anything about broad epics.

Each session of the first trial listed about 70 pages, and about 60 of them were in neither of the two target lists. An agent judged afterward that about 30% of those that two or more setups had listed do bind the work. That makes the target lists incomplete, which is a reason for the [pooled grading](#ground-truth-pooling-and-grading) below. Until the pages have pooled, blind grades, the precision of either trial's lists says nothing.

An agent read the session records of the first trial and sorted its 77 misses:

| Reason for a miss | Misses |
| --- | --- |
| The agent stood on a page with a link to it and didn't follow | 30 |
| The agent never opened a page that leads to it | 21 |
| No page leads to it | 16 |
| The agent opened it and left it out | 10 |

The control had 28 misses. On 24 of them, the agent had the page's path, or a link to it, on the screen but didn't open the page. That also comes from the session records, sorted by an agent.

Both trials have limits. Each had one session for each case and setup. They measured which pages an agent lists, not whether its finished work got better. Neither tested text search inside `af` or semantic search, so they say nothing about whether meaning finds the pages that words and links miss.

- **First trial.** Its first setup isn't the control with built-in search only, because its starting pages came from `af kb assemble` and its agent could run programs in the shell.
- **Second trial.** The harness gives this model no search tool of its own, so built-in search was `rg` and `grep` through a guarded shell. The links in the pages' front matter stayed in the files, which means that the trial measures what the command and its starting pages add, and not what the links add.

## Pilots first

This RFC **proposes** to start small. One pilot tests the grading, and the other measures noise.

1. **Grading.** *Do two graders give a page the same grade?* Graders from two providers judge the same pages blind, without seeing which method found a page or what the other grader said. The report shows how often they agree, also corrected for chance, and where they don't. Before the run, somebody sets the lowest agreement that's good enough.
   - With agreement at or above that, later runs use these grades.
   - Below it, the grading instructions get better first and the pilot runs again, because every later score rests on these grades.
2. **Spread between runs.** *How much of a difference between setups is only chance from one run to the next?* Both setups of one comparison, the control and one with `af kb`, run a small set of cases more than once, because later evaluations compare two setups on the same case. Until now each case had one session, so nobody knows.
   - If the difference on one case varies a lot between runs, later evaluations add runs for each case.
   - If it varies little next to how much it varies between cases, later evaluations add cases.

## Tier 1: model-free Bazel regression test

Every pull request that changes search, indexing, or `af kb assemble` runs a deterministic offline Go test through Bazel (for example `//internal/modules/knowledge/evals:retrieval_eval_test`). Using only local CPU and a checked-in fixture corpus of saved queries and replayed pull requests, it exercises the real indexing, relation-walking, and ranking code.

### Measures

Because retrieval results enter an agent's context window directly, noise hurts almost as much as missing pages. The test computes three complementary metrics at fixed cutoff `k = 10`:

| Metric | Formula and meaning | Why this metric |
| --- | --- | --- |
| **Recall@10** | Fraction of relevant pages (grade ≥ 1) present in the top 10 results | Measures whether retrieval actually finds the pages that relations missed |
| **Precision-weighted F0.5@10** | `1.25 × (P@10 × R@10) / (0.25 × P@10 + R@10)`, weighting precision four times as heavily as recall, reported alongside raw Precision@10 | Guards against flooding context with hits that don't help (in the replay, no brief and no review of the pull request named 629 of the 710 added pages) |
| **Condensed nDCG@10 (and binary preference)** | Computes normalized discounted cumulative gain (gain `2^grade - 1` divided by `log2(rank + 1)`) after dropping ungraded documents from the ranked list, reported beside binary preference | Ignores ungraded pages instead of counting newly discovered relevant pages as wrong before grading catches up |

An ungraded page counts as not relevant in Precision@10 and F0.5@10 (**proposed**), so a change can't fill the list with pages that nobody has judged. A change that finds good new pages can then fail until somebody grades them.

The test also reports the **ungraded rate@10** (share of top-10 results lacking a judgment). If ungraded rate@10 exceeds 20%, the test emits a warning so the evaluation maintainer queues those pages for grading.

### Setting the regression threshold

Because Tier 1 runs deterministically on pinned inputs, metric variance between identical runs is zero. The suite stores a baseline JSON file beside the test containing the per-stratum scores (exact terms, facet queries, natural-language questions, and replayed PRs) from the last accepted baseline.

- A change **fails the Bazel test** if any stratum drops below its baseline limit by more than a small tie tolerance: `0.005` on condensed nDCG@10, `0.01` on F0.5@10, or `0.01` on Recall@10, or if any mandatory regression case (an earlier fixed retrieval bug) drops out of the top 10.
- A change **never lowers a limit in the same pull request** that changes search code. Raising the baseline after an improvement happens in a dedicated baseline-update commit owned by the evaluation maintainer.

## Tier 2: scheduled agent suite

**Proposed for after the pilots.** Neither this suite nor the gate before a major change starts with the approval of this RFC.

Before any major change to ranking, embedding models, re-rankers, or code-graph features, and otherwise at most once a week, the harness runs full agent tasks across **five setups** on identical pinned cases. Tier 2 writes a report and doesn't block merges.

| Setup | What the agent receives | What it isolates |
| --- | --- | --- |
| **1. Control (decided)** | Built-in file search only (grep, glob, read), without the `af` binary | True baseline showing what frontier models do on their own |
| **2. Passive index** | Control plus a small compressed index of knowledge base titles and paths in the prompt, with no `af` search | Tests whether a static overview captures most of the lift cheaply (see [Research](research.md#vercel-agentsmd-against-skills)) |
| **3. Current `af kb assemble`** | Today's relation-only `af kb assemble` output, plus built-in tools | Isolates the marginal value of adding search over existing relations |
| **4. New search** | Relation-backed `af kb assemble` with appended search results and `af kb` search commands | The system under test |
| **5. Oracle (ceiling)** | The exact right pages supplied up front | Establishes the upper bound of what retrieval can improve. If Oracle doesn't beat Control on a task set, retrieval isn't the bottleneck |

A harness may give a model no search tool of its own. There the control gets the file reader and a shell that a hook limits to `rg`, `grep`, `find`, and `ls`. Each report says which of the two kinds of control it ran.

Comparing Setup 4 against both Setup 1 (Control) and Setup 5 (Oracle) prevents chasing noise on saturated tasks, a failure mode highlighted by the [Evidence-Ladder audit](research.md#evidence-ladder-audit-of-multi-hop-benchmarks).

## Task groups, never averaged

Agent evaluations split finished work into three distinct groups. Reports present each group separately and **never combine them into one composite score**.

| Task group | Primary measures | Success bar |
| --- | --- | --- |
| **Code** | Hidden test pass rate (merge-ready), wall-clock time, and token count | Break-even on outcome, time, and tokens is enough (decided) |
| **Design and planning** | Contradicted prior rulings, cited use of earlier trials, and questions re-asked after an earlier ruling decided them | Fewer contradicted rulings and repeated questions than Control and Setup 3 |
| **Review (validation and verification)** | Confirmed real faults caught (recall), false alarms and false blocks on clean changes, and citing the right rule or requirement | Higher confirmed-fault recall and accurate rule citations without raising false blocks |

### Why review starts first

After the pilots, Tier 2 starts with the **review** group because review answers check cleanly against ground truth:

- **Faulty cases** come from real merged or reviewed pull requests that contained a concrete fault later confirmed and fixed (such as a violated requirement, a missed security control, a broken edge case, or a rule contradiction).
- **Clean controls** come from verified changes with no confirmed fault, mixed into the same blind batch to measure false-block rate.
- **Vague blocks don't score as hits.** A review that merely outputs `block` without identifying the confirmed fault and its mechanism misses on recall and counts as a false alarm if it flags an unrelated area.

Code and design/planning suites join after the review harness passes calibration and runs steadily.

## Comparing how answers show the graph

[Retrieval](retrieval.md#showing-the-graph-to-the-agent) proposes the forms A to D, each with the same pages, and this comparison doesn't cross them with the five setups. Setup 4 uses today's form, so its runs are form B. A, C and D add one arm each, with the same tools as setup 4 and, for D, the walk command.

After the pilots, run them on the review cases first, once, and again only when the form changes. With 45 review cases that's 135 extra runs. A and C differ from B only in form. D changes which pages the agent reads. Give it a report of its own.

Each arm reports finished work in the three [task groups](#task-groups-never-averaged) and which pages the agent read, and not only which pages it found. Keep the tokens of the list equal across forms, or report them beside the result. With 30 faulty cases, only a large effect on recall shows, and more arms need a stricter correction.

## Tracing

A separate evaluation covers [tracing](tracing.md). Its cases are review tasks whose right links somebody confirmed. Before a run, the harness removes some of those links on purpose, both tags and relations, in the isolated clone. The score counts:

- links that the agent missed,
- wrong links that it claimed, including a suggestion that it shows as recorded,
- removed links that the agent reported as gaps.

It runs when tracing changes, not every week.

## Ground truth, pooling, and grading

**Pooling across all methods.** Earlier embedding trials showed that judging only one retriever's outputs penalizes other retrievers for finding valid ungraded pages. To build relevance judgments for Tier 1 and oracle sets for Tier 2, the harness pools the top candidates returned by every method (relation traversal, BM25, semantic search, hybrid merge, and pages cited by agents during runs). It then deduplicates the pool by `x-afakt-id` and grades each item.

**Blind cross-provider agent grading.**

1. Grading agents from **two different model providers** read each candidate page alongside the task prompt and diff, without seeing which method retrieved the page or which setup produced a review. No grader judges work that its own model produced, as far as two other providers are available (**proposed**). When they aren't, the report lists each grader that judged its own model's work. Those scores appear apart from the rest.
2. Each grader assigns a graded relevance score (`0` = irrelevant, `1` = useful context, `2` = directly governs or answers the task). For review traces, it checks whether the confirmed fault and governing rule appear accurately.
3. Ungraded pages discovered in later runs enter a grading queue. Until graded, only the condensed measures leave them out.
4. The operator spot-checks a small sample of each batch, focusing on cases where the two graders disagree.
5. Every report and dataset labels these grades explicitly as **agent-judged**, never human-judged.

## Case construction and anti-leakage

- **Pinned to the parent commit.** Every case checks out the exact Git commit right before the original pull request or design task, inside an isolated clone stripped of Git remotes, later commit history, later knowledge base pages, and pull request comments. An agent can't look up the answer in Git log or newer docs.
- **No public pages (proposed).** The runs have no access to the public repository's pages, through any tool, because a clone without remotes doesn't keep an agent from finding the published fix on the web.
- **Permanent identifiers.** Ground-truth page lists store each page's permanent `x-afakt-id`, never fragile paths, so later documentation moves don't break historical cases.
- **Tuning split and held-out split.** Cases divide into a tuning set (used during ranking and prompt iteration) and a locked held-out set (at least one third of cases, never inspected during tuning and run only before promotion decisions).
- **Continuous case intake.** Whenever a review cites a knowledge base page that the task brief omitted, that pull request enters a candidate queue for new Tier 1 and Tier 2 cases.

## Sample size and statistical arithmetic

Every evaluation report states the number of cases (`n`), the 95% confidence interval for each paired difference, and the **smallest detectable gap** at 80% power. A smaller gap doesn't rank setups. Nor does it show that they're the same. Whoever wants to claim that a cheaper setup loses nothing sets the largest loss that's still acceptable before the run, and tests against that (**proposed**).

### Assumptions checked

Each setup runs on the same `n` cases (paired design), tested with a two-sided paired test at `alpha = 0.05` and 80% power (`t` critical sum `t_{n-1, 0.975} + t_{n-1, 0.80}` = `3.01` at `n = 15`, `2.90` at `n = 30`, `2.87` at `n = 45`, `2.85` at `n = 60`).

The smallest gap is that sum times `sigma_d`, the standard deviation of the paired difference, divided by `sqrt(n)`.

- **Continuous paired score.** The [agent trials](#agent-trials) give the measurement: for the recall of the 50 pages in each case, each setup against the control, `sigma_d` was 0.16, 0.26, and 0.29. With 15 cases that's only a rough estimate, and the plan takes the larger two. Nobody has measured it for another score, such as a rubric on a review.
- **Binary paired outcome** (such as catching one confirmed fault in a PR, or triggering a false block on a clean PR): each paired difference is `-1`, `0`, or `+1`, so its standard deviation is `sqrt(p_d - delta^2) ≈ sqrt(p_d)`, where `p_d` is the share of cases where two setups disagree. The table assumes `p_d = 0.20` to `0.25`.

| Cases `n` | Total runs (5 setups) | Continuous smallest gap (`sigma_d = 0.26..0.29`) | Binary smallest gap (`p_d = 0.20..0.25`) |
| --- | --- | --- | --- |
| 15 | 75 | 20.2 to 22.5 pts | 34.8 to 38.9 pts |
| 30 | 150 | 13.8 to 15.4 pts | 23.7 to 26.5 pts |
| 45 | 225 | 11.1 to 12.4 pts | 19.1 to 21.4 pts |
| 60 | 300 | 9.6 to 10.7 pts | 16.4 to 18.4 pts |

Comparing four setups against the control divides `alpha` by 4, which makes each gap in the table about a fifth to a quarter larger.

Showing a continuous gap of 5 points takes about 215 to 265 cases, without that correction. By the same formula, a binary gap of 10 points takes **about 160 to 200 faulty cases** (800 to 1,000 runs across 5 setups), which exceeds what one weekly batch can afford.

**Cases aren't equal.** In the trials, 24 of the 50 pages come from 2 of the 15 cases, so by weight the 15 cases count like about 7. This RFC **proposes** that somebody chooses the main measure before a run: the mean of each case's recall, with the count over all pages beside it.

### Recommended case counts

This RFC **proposes** these counts for after the pilots.

1. **Routine weekly review suite: 45 pull requests** (30 faulty cases plus 15 clean controls, 225 agent runs). On single-fault binary outcomes, this detects large shifts (about 24 to 27 points on recall and 35 to 39 points on false blocks). On continuous rubric scores, it detects about 11 to 12 points if they spread like the page recall above.
2. **Promotion gate before major ranking, model, or code-graph changes: 60 pull requests** (45 faulty cases plus 15 clean controls, 300 agent runs including the held-out split). This narrows the binary recall threshold to about 19 to 21 points and the continuous threshold to about 10 to 11 points, both without the correction.
3. **Never average across groups or claim wins below the threshold.** Smaller shifts wait until evidence accumulates across repeated runs or larger case pools rather than guiding tuning on noise.

## Process and governance

![Real pull requests and reviews become pinned cases, which feed the Tier 1 test on every change and the Tier 2 agent runs. Blind grading adds judgments to the cases and writes a report, and a promotion can raise the Tier 1 limits.](./eval-loop.d2)

### Separation of duties

The person or agent whose work an evaluation scores never alters that evaluation:

- **Search implementers** change indexing, retrieval, ranking, and `af kb` code, and may read summary reports and tuning-set failures. They can't change Tier 1 baseline limits, grading rubrics, or the held-out case set in the same pull request. A pull request changing search code never edits evaluation cases.
- **The evaluation maintainer** (a separate duty or independent reviewer who didn't author the search change) curates new cases from missed reviewer citations and retires obsolete or ceiling-saturated cases (cases every setup solves identically twice in a row). That maintainer also updates Tier 1 baseline files after verified improvements and audits grader agreement.

### Cadence, cost caps, and priority

This RFC **proposes** these batches and their costs for after the pilots. The first agent trial gives a measure of cost. Its 45 sessions took about 6 hours of agent time, 11.8 million new input tokens, 2.3 million output tokens and 175 million cached ones. At that rate:

| Batch | Runs | Agent time | New input | Output | Cached input |
| --- | --- | --- | --- | --- | --- |
| Weekly suite | 225 | 30 hours | 59 million | 11.5 million | 875 million |
| Gate before a major change | 300 | 40 hours | 79 million | 15 million | 1.17 billion |

These are estimates. The trial's sessions only looked for pages, so a run that finishes a review or a design can cost more. Nobody has checked that 225 runs a week fit within 5% of an account's week. As a **proposal**, with numbers that nobody has tested:

- **The limit comes first.** Tier 2 uses at most 5% of each provider account's weekly quota. Runs stop right away if a shared account passes 60% of its seven-day window or signals quota pressure. An earlier set of evaluation runs paused after 32 of 384, partly to save quota.
- **Only changes trigger runs.** A batch waits until search, the form of the pages, or a model has changed since the last report.
- **A full limit means a longer interval.** When a batch hits the limit, the next one comes later.
- **Urgent work comes first.** Runs use spare headroom, such as a Sunday morning UTC after weekly windows reset, at lower priority than builds, reviews, and incident response.
- **Somebody reads each report.** The evaluation maintainer and the search owner review it. A bad report (a detectable drop below Control or setup 3, or more false blocks on clean changes) halts promotion of the candidate, opens a follow-up task, and never relaxes a threshold in silence.

### Private storage and public visibility

- **Private repository.** Full Tier 2 run logs, agent transcripts, per-case grading records, held-out case definitions, and private-repository tasks live in a private evaluation repository.
- **Public readers (this repository).** Public readers see the evaluation harness code, metric definitions, the Tier 1 model-free Bazel test over public repository pages, and high-level method and status updates. They don't see private run traces, private repository diffs, or private case identifiers.
