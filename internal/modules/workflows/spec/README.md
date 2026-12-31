<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow language experiments

Use this package to try a rule before adding it to the [workflow engine design](../../../../docs/src/content/docs/knowledge/engineering/architecture/workflow-engine/index.md). The example describes observations of one wait. It leaves workflow syntax and deadline policy open.

## Check the example

Run these commands from the repository root. Both use the CUE version that the repository pins.

```sh
bazel test //internal/modules/workflows/spec:cue_test
```

For the second, install the full Racket distribution with Redex. Use Racket 8.16. Run this test locally on request. Workflow authors can use the structural check without Racket.

```sh
bazel test --test_env=RACKET="$(command -v racket)" \
  //internal/modules/workflows/spec:redex_test
```

Both targets check [the cases](cases.json) against [the CUE schema](wait.cue). A negative deadline fails this check. Change the expected result at the deadline to `answered` instead. That edit passes the schema check, but the second test reports the case index and the derivation that disagrees.

## Read the rule

[The Redex model](wait.rkt) defines one step for an open wait. The wait ends with an answer if the receipt predates the deadline, even if the timer has fired. A receipt at the deadline counts as late in this experiment.

Expiry requires the timer to fire and the service to certify that the observation includes every receipt from before the deadline (`sealed`). A missing or late receipt alone can't establish expiry. The model assumes the certificate is truthful.

Each case expects one derivation for an answer or expiry. A case with `stay` expects none. An open wait may need more evidence. A terminal wait can't settle again.
