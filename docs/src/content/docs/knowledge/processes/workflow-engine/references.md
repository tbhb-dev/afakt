---
type: Guide
title: Workflow engine references
description: An annotated bibliography for the design, specification, validation, and verification of afakt's workflow engine.
x-afakt-id: 01mb6gsjwxfxfbz5jk7v9dzkhr
x-afakt-guide-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T03:17:18Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  label: References
  order: 1
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine references

Suppose a workflow starts two checks and one fails. Does the other check stop? Can its result still count? Start with the workflow patterns for the names of the choices, then use the readings on language design to specify which outcomes a program allows. A test can try to produce an outcome it forbids.

The tools below illustrate methods. Each design still needs to justify the features and dependencies it adopts.

## Systems engineering

Start with the International Council on Systems Engineering (INCOSE) to decide what to specify and how to check it. The links lead to publication records. You may need to sign in as a member or buy a copy to read the full text.

- [Systems Engineering Handbook](https://www.incose.org/resource/incose-systems-engineering-handbook-a-guide-for-system-life-cycle-processes-and-activities-5th-edition/), fifth edition, 2023. Sections 2.3.5.2 through 2.3.5.5 connect stakeholder needs to system requirements, architecture, and design. Use sections 2.3.5.9 and 2.3.5.11 to plan verification and validation.
- [Needs and Requirements Manual](https://portal.incose.org/ItemDetail?Category=EBOOKS&WebsiteKey=d4c31fa4-467a-4959-b48b-cae3ea93e516&iProductCode=NRM2), version 2, 2025. Start with section 6.2.2 on traceability. For example, trace an operator's need to stop work to a requirement on the engine and then to the evidence that work stopped. Section 10.1.3 covers the choice of method.
- [Guide to Needs and Requirements](https://portal.incose.org/Web/iCore/Store/StoreLayouts/Item_Detail.aspx?Category=EBOOKS&iProductCode=GUIDENEEDSREQ), version 1.0, 2022. Appendix C gives questions to ask when someone asks for a specific solution. Section 3.1.3.1 covers how to turn the answers into requirements.
- [Guide to Writing Requirements](https://portal.incose.org/Web/iCore/Store/StoreLayouts/Item_Detail.aspx?Category=EBOOKS&iProductCode=GUIDEWRITEREQ), version 4, 2023. Use sections 2 and 3 to review each statement and then the set as a whole. For example, do the rules agree on what happens when a result arrives during cancellation? Appendix C gives patterns for writing the rules.
- [Guide to Verification and Validation](https://portal.incose.org/Web/iCore/Store/StoreLayouts/Item_Detail.aspx?Category=EBOOKS&iProductCode=GUIDEVERIF), version 1.0, 2022. Section 2.1 covers success criteria and the choice of method. Read section 3 before testing the engine itself. It deals with how to check the needs and requirements that the tests depend on.
- [Requirements and Architecture within Modelling Context](https://portal.incose.org/Web/iCore/Store/StoreLayouts/Item_Detail.aspx?Category=EBOOKS&iProductCode=REQUIREWTEMODEL), Association Française d’Ingénierie Système, 2016. Compare sections 2.3 and 2.4. Does a state diagram help a reviewer find gaps in the prose, or does the diagram itself define the permitted transitions?
- [INCOSE guide to managing a portfolio of models](https://portal.incose.org/Web/iCore/Store/StoreLayouts/Item_Detail.aspx?Category=EBOOKS&iProductCode=MODELPORTFOLIO "Model Portfolio Management Guide"), version 1.0, 2023. Section 4.2 covers how to keep track of models and their data. If a reference interpreter and a formal model disagree, which revision of the language does each describe?

## Workflow design

- Workflow Management Coalition. [Terminology & Glossary](https://wfmc.org/wp-content/uploads/2022/09/TC-1011_term_glossary_v3.pdf), issue 3.0, 1999. Start with the distinction between a process definition and an instance. Compare the meanings of activity and work item with [afakt's terms](/knowledge/terms/) before using either.
- N. Russell, A. ter Hofstede, W. van der Aalst, and N. Mulyar. [Workflow control-flow patterns: a revised view](https://research.tue.nl/p/en/research-outputs/workflow-control-flow-patterns-a-revised-view), 2006. Each pattern gives conditions for its use and criteria for deciding whether an engine supports it. Compare the joins when a choice can skip a branch.
- N. Russell, A. ter Hofstede, D. Edmond, and W. van der Aalst. [Workflow data patterns: identification, representation and tool support](https://doi.org/10.1007/11568322_23), 2005. Ask which steps can see a value, how they pass it on and what happens when two steps write it.
- N. Russell, W. van der Aalst, and A. ter Hofstede. [Workflow exception patterns](https://doi.org/10.1007/11767138_20), 2006. Separate what happens to the failed activity from what happens to the rest of the work. Look for effects that need compensation.

## Language specification

- Robert Harper. [Practical Foundations for Programming Languages](https://www.cs.cmu.edu/~rwh/pfpl/index.html), second edition, 2016. Start with abstract syntax and binding. The chapters on statics and dynamics separate what a checker can establish before a run from what each step does.
- Gordon D. Plotkin. [A Structural Approach to Operational Semantics](https://homepages.inf.ed.ac.uk/gdp/publications/sos_jlap.pdf), 1981, reprinted in 2004. Chapter 1 introduces transition systems. Use the rules as examples of how to state when a step can run and what it changes.
- Benjamin C. Pierce and others. [Small-step Operational Semantics](https://softwarefoundations.cis.upenn.edu/plf-current/Smallstep.html) and [Type Systems](https://softwarefoundations.cis.upenn.edu/plf-current/Types.html), *Software Foundations*, volume 2. The first distinguishes a stuck program from one that runs forever. The second works through progress and preservation. For a workflow, decide how to recognize a valid wait.
- John C. Reynolds. [Definitional interpreters for higher-order programming languages](https://doi.org/10.1145/800194.805852), 1972. When writing a reference interpreter, check which choices about evaluation order it inherits from its host language.
- [State Chart XML](https://www.w3.org/TR/scxml/), W3C Recommendation, 2015. Appendix D gives an interpreter algorithm. Follow one event through transition selection, exit actions and entry actions to see how a specification resolves competing transitions.

## Requirements and validation

- Alistair Mavin. [Easy Approach to Requirements Syntax](https://alistairmavin.com/ears/). Compare a response to an event with a rule that applies throughout a state. The [afakt procedure for requirements](../requirements-management/manage-requirements.md) shows how to write each in a record and link it to its origin.
- National Aeronautics and Space Administration. *Systems Engineering Handbook*, revision 2, [5.3 Product Verification](https://www.nasa.gov/reference/5-3-product-verification/) and [5.4 Product Validation](https://www.nasa.gov/reference/5-4-product-validation/). Verification calls for evidence that the product meets a requirement. For validation, try the result with the people who need it in the setting where they work.
- afakt. [Requirements management](../requirements-management/index.md) and [Work and requirements](../../engineering/architecture/work-management/requirements.md). The first tells where to record an external limit or a user need. The second proposes how to judge a result against the original intent, even when every check passed.

## Verification

- W. van der Aalst and others. [Soundness of workflow nets: classification, decidability, and analysis](https://doi.org/10.1007/s00165-010-0161-4), 2011. Compare the option to complete, proper completion, and the absence of dead transitions. Check which assumptions about the workflow model each result needs.
- Leslie Lamport. [Safety, Liveness, and Fairness](https://lamport.azurewebsites.net/tla/safety-liveness.pdf), 2019. Use the distinction to ask two questions about cancellation. What must never start after a stop? Under what assumptions does all work in progress come to a stop?
- Leslie Lamport. [Specifying Systems](https://lamport.azurewebsites.net/tla/book.html), 2002. Chapters 8 and 14 cover liveness, fairness and the model checker for TLA+. Record the bounds of the model alongside any result.
- Matthias Felleisen, Robert Bruce Findler, and Matthew Flatt. [Semantics Engineering with `PLT` Redex](https://redex.racket-lang.org/index.html), 2009. An example of making a grammar and its reduction rules executable. Try to find a term for which two rules give different answers.
- Jan Tretmans. [Model Based Testing with Labelled Transition Systems](https://doi.org/10.1007/978-3-540-78917-8_1), 2008. Compare what the engine can emit after an input trace with the set of outputs the specification allows. Silence can be an observation too.
- Koen Claessen and John Hughes. [QuickCheck: a lightweight tool for random testing of Haskell programs](https://doi.org/10.1145/351240.351266), 2000. Pair a property with a generator that can put the program in a state where the property might fail.
- afakt. [Go testing rules](../../../../../rules/engineering/go/testing.yaml) and [How to test Go code](../../engineering/guides/go-testing.md). See how to record a witness for a safety property and compare the effects of a model and a program after each event in a trace.

## Running a workflow on Temporal

- Temporal. [Workflow Definition](https://docs.temporal.io/workflow-definition), [Workflow Execution](https://docs.temporal.io/workflow-execution), and [Event History](https://docs.temporal.io/encyclopedia/event-history). Follow a command from a worker into history and back through replay. Compare the terms in these pages with the names the interpreter uses for its own steps.
- Temporal. [Continue-As-New in Go](https://docs.temporal.io/develop/go/workflows/continue-as-new). A new run keeps the workflow ID and starts a fresh history. Which values does the runtime need to pass to the next run?
- Temporal. [Testing in Go](https://docs.temporal.io/develop/go/best-practices/testing-suite) and [WorkflowReplayer](https://pkg.go.dev/go.temporal.io/sdk/worker#WorkflowReplayer). Compare a test that advances time with a replay of a recorded history. Check the route and result separately when two routes can issue the same commands.
- Malcolm Featonby. [Making retries safe with idempotent APIs](https://aws.amazon.com/builders-library/making-retries-safe-with-idempotent-APIs/), *Amazon Builders' Library*. Consider a lost reply after an operation succeeds. What lets the service distinguish a retry from a second request for the same work?

## Open source interpreters on Temporal

Compare what each program does when a branch finishes and another still has work to do. The links point to the revisions under discussion.

- Temporal. [A small interpreter in Go](https://github.com/temporalio/samples-go/blob/7085b0f68e32e9ea765f63bce8f9c3afd786e2fd/dsl/workflow.go). Start with `Statement` and follow a sequence into `Parallel.execute`. When one activity fails, what does the caller know about the others when the function returns?
- Zigflow. [Competing branches](https://github.com/zigflow/zigflow/blob/06d346805ca3e682ad7e51dd3cc106e42021e65c/pkg/zigflow/tasks/task_builder_fork.go). In `exec`, follow the child workflows from the first result to cancellation. Compare the point where a branch receives a request to stop with the point where its parent can tell that it stopped.
- Indeed. [A snapshot for the next run](https://github.com/indeedeng/iwf/blob/47bd02a73cf965cf4ded0832271ba9869071ce21/service/interpreter/continueAsNewer.go) in the Indeed Workflow Framework. Compare the work that `GetSnapshot` saves for a fresh start with the work it saves for resumption. Which effects could happen twice if the next run started all the work from scratch?
- Tracecat. [The workflow](https://github.com/TracecatHQ/tracecat/blob/519fce2330924acbe7134be3b3059a346c49b4f3/tracecat/dsl/workflow.py) and [the scheduler](https://github.com/TracecatHQ/tracecat/blob/519fce2330924acbe7134be3b3059a346c49b4f3/tracecat/dsl/scheduler.py). Follow a task with two dependencies through `DSLScheduler`. If a condition skips one dependency, what can run under each choice of `join_strategy`?

## The interpreter experiment

The paths below start at the root of [the interpreter experiment](https://github.com/tbhb-dev/temporal-interpreter/tree/6e4be09a51cb223a2e7cac053aba0286b49b6fce) at commit `6e4be09a51cb223a2e7cac053aba0286b49b6fce`.

- `docs/types-and-dataflow.md` and `docs/v2.md` compare the proposed language with the subset the interpreter runs. In the repair loop, follow which failure each visit receives.
- `docs/verification.md` and `spec/V2.tla` distinguish a model that the interpreter generates from one that someone wrote independently. Compare the event traces each can check.
- `docs/durability.md` and `internal/runtime/replay_test.go` cover worker loss and replay. The tests compare the interpreter's choices with the recorded steps and check the sequence of commands that Temporal receives.
