#lang racket
;; SPDX-License-Identifier: Apache-2.0
;; Copyright Tony Burns

(require redex/reduction-semantics json)

;; One scheduled path. The first attempt fails once.
(define-language Repair
  [state (fix natural natural) (verify natural) (done string)])

(define (rules budget limit result)
  (reduction-relation Repair #:domain state
    (--> (fix 1 1) (fix 1 2) (side-condition (>= budget 2)) retry)
    (--> (fix 1 2) (verify 1) delivered)
    (--> (verify 1) (fix 2 1) (side-condition (>= limit 2)) repair)
    (--> (fix 2 1) (verify 2) delivered-again)
    (--> (verify 2) (done ,result) pass)))

(module+ main
  (define (load-file path) (call-with-input-file path read-json))
  (define call (load-file "examples/call.json"))
  (define end (load-file "examples/return.json"))
  (define step (rules (hash-ref (hash-ref call 'retry) 'maxAttempts)
                      (hash-ref call 'maxVisits) (hash-ref end 'outcome)))
  (define trace (load-file "trace.json"))
  (let loop ([state '(fix 1 1)] [rows trace])
    (unless (and (pair? rows) (equal? (format "~s" state) (first (first rows))))
      (error 'trace "expected ~s" state))
    (match (apply-reduction-relation step state)
      [(list next) (loop next (cdr rows))]
      ['() (unless (and (null? (cdr rows)) (equal? state '(done "passed")))
             (error 'trace "wrong terminal state"))])))
