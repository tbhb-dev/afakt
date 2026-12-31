#lang racket/base
;; SPDX-License-Identifier: Apache-2.0
;; Copyright Tony Burns

(require json racket/list redex/reduction-semantics)

(define-language Wait
  [phase open answered expired]
  [receipt none n]
  [n natural]
  [flag boolean])

(define-judgment-form Wait
  #:mode (timely I I)
  #:contract (timely receipt n)
  [(side-condition ,(< (term n_received) (term n_deadline)))
   ----------------------------------------- "before-deadline"
   (timely n_received n_deadline)])

(define-judgment-form Wait
  #:mode (no-timely-receipt I I)
  #:contract (no-timely-receipt receipt n)
  [----------------------------------------- "no-receipt"
   (no-timely-receipt none n_deadline)]
  [(side-condition ,(>= (term n_received) (term n_deadline)))
   ----------------------------------------- "at-or-after-deadline"
   (no-timely-receipt n_received n_deadline)])

(define-judgment-form Wait
  #:mode (settle I I I I I O)
  #:contract (settle phase receipt n flag flag phase)
  [(timely receipt n_deadline)
   ----------------------------------------- "answer"
   (settle open receipt n_deadline flag_fired flag_sealed answered)]
  [(no-timely-receipt receipt n_deadline)
   ----------------------------------------- "expire"
   (settle open receipt n_deadline #t #t expired)])

(define (settlements phase receipt deadline fired sealed)
  (build-derivations (settle ,phase ,receipt ,deadline ,fired ,sealed phase_result)))

(module+ main
  (define cases (call-with-input-file (vector-ref (current-command-line-arguments) 0) read-json))
  (for ([sample (in-list cases)] [index (in-naturals)])
    (define (field key) (hash-ref sample key))
    (define proofs
      (settlements (string->symbol (field 'phase))
                   (if (eq? 'null (field 'receipt)) 'none (field 'receipt))
                   (field 'deadline)
                   (field 'timer)
                   (field 'sealed)))
    (define expected (string->symbol (field 'expected)))
    (define outcomes (for/list ([proof proofs]) (last (derivation-term proof))))
    (unless (equal? outcomes (if (eq? expected 'stay) '() (list expected)))
      (error 'settle "case ~a expected ~a, got ~s for ~s" index expected proofs sample))))
