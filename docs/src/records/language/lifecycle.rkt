#lang racket
;; SPDX-License-Identifier: Apache-2.0
;; Copyright Tony Burns
(require redex/reduction-semantics json)

;; One call, at most one retry. The scenario fixes the observations.
(define-language Call
  [scenario success skip absent retry limit]
  [phase entry beforeInput input guard beforeExecution execute afterExecution
         beforeRetry backoff retryReady onSkip beforeOutput output afterOutput
         beforeComplete complete afterComplete route onLimit]
  [state (scenario phase natural natural)])

(define step
  (reduction-relation Call #:domain state
    (--> (limit entry 0 0) (limit onLimit 0 0))
    (--> (scenario entry 0 0) (scenario beforeInput 1 0)
         (side-condition (not (equal? (term scenario) 'limit))))
    (--> (scenario beforeInput 1 0) (scenario input 1 0))
    (--> (scenario input 1 0) (scenario guard 1 0))
    (--> (skip guard 1 0) (skip onSkip 1 0))
    (--> (skip onSkip 1 0) (skip beforeOutput 1 0))
    (--> (absent guard 1 0) (absent onSkip 1 0))
    (--> (absent onSkip 1 0) (absent beforeComplete 1 0))
    (--> (scenario guard 1 0) (scenario beforeExecution 1 1)
         (side-condition (not (memq (term scenario) '(skip absent)))))
    (--> (scenario beforeExecution 1 natural) (scenario execute 1 natural))
    (--> (scenario execute 1 natural) (scenario afterExecution 1 natural))
    (--> (retry afterExecution 1 1) (retry beforeRetry 1 1))
    (--> (retry beforeRetry 1 1) (retry backoff 1 1))
    (--> (retry backoff 1 1) (retry retryReady 1 1))
    (--> (retry retryReady 1 1) (retry beforeExecution 1 2))
    (--> (success afterExecution 1 1) (success beforeOutput 1 1))
    (--> (retry afterExecution 1 2) (retry beforeOutput 1 2))
    (--> (scenario beforeOutput 1 natural) (scenario output 1 natural))
    (--> (scenario output 1 natural) (scenario afterOutput 1 natural))
    (--> (scenario afterOutput 1 natural) (scenario beforeComplete 1 natural))
    (--> (scenario beforeComplete 1 natural) (scenario complete 1 natural))
    (--> (scenario complete 1 natural) (scenario afterComplete 1 natural))
    (--> (scenario afterComplete 1 natural) (scenario route 1 natural))))

(define (trace scenario)
  (let loop ([state (list scenario 'entry 0 0)])
    (match-define (list _ phase visits attempts) state)
    (cons (hasheq 'phase (symbol->string phase) 'visits visits 'attempts attempts)
          (match (apply-reduction-relation step state)
            [(list next) (loop next)]
            ['() (unless (memq phase '(route onLimit)) (error 'stuck "~s" state)) '()]))))

(define paths (for/hasheq ([s '(success skip absent retry limit)]) (values s (trace s))))
(if (equal? (current-command-line-arguments) #("--emit"))
    (begin (write-json paths) (newline))
    (unless (equal? paths (call-with-input-file "lifecycle.json" read-json))
      (error 'lifecycle "Preview differs from the model. Inspect racket lifecycle.rkt --emit")))
