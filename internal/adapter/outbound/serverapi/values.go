// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"errors"
	"fmt"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
)

// The commands show and compare the words of the domain, so this package puts them in
// place of the API's values in each answer.

// translate does that for one answer. A value that it can't read is an
// [serverv1.ErrValue], and never becomes an empty word.
func translate(answer any) error {
	switch answer := answer.(type) {
	case *serverv1.Secret:
		return secretWords(answer)
	case *serverv1.SecretList:
		return each(answer.Secrets, secretWords)
	case *serverv1.LLMProfile:
		return profileWords(answer)
	case *serverv1.LLMProfileList:
		return each(answer.Profiles, profileWords)
	case *serverv1.Worker:
		return workerWords(answer)
	case *serverv1.WorkerList:
		return each(answer.Workers, workerWords)
	case *serverv1.WorkerRemoval:
		return heldWords(&answer.Workloads)
	case *serverv1.WorkerReportAnswer:
		if answer.Stops != nil {
			return each(*answer.Stops, func(stop *serverv1.WorkerStop) error {
				return word(&stop.Reason)
			})
		}
	}

	return nil
}

func each[T any](items []T, words func(*T) error) error {
	var failed error

	for i := range items {
		failed = errors.Join(failed, words(&items[i]))
	}

	return failed
}

// word translates a value of an open set, such as a reason.
func word[V ~string](value *V) error {
	translated, err := serverv1.Word(*value)
	if err != nil {
		return errors.Join(err)
	}

	*value = V(translated)

	return nil
}

// listed translates a value of one of the schemas' lists, and refuses one that the list
// doesn't have.
func listed[V interface {
	~string
	Valid() bool
}](value *V) error {
	if !(*value).Valid() {
		return fmt.Errorf("%w: %.64q", serverv1.ErrValue, string(*value))
	}

	return word(value)
}

// The condition reasons of a worker, and its condition's type, are already written the
// same way on both sides.
func workerWords(worker *serverv1.Worker) error {
	err := each(worker.Status.Conditions, func(condition *serverv1.WorkerCondition) error {
		return listed(&condition.Status)
	})
	if worker.Workloads != nil {
		err = errors.Join(err, heldWords(worker.Workloads))
	}

	return err
}

func heldWords(held *serverv1.WorkerWorkloads) error {
	return each(held.Items, func(item *serverv1.WorkerWorkload) error {
		return listed(&item.State)
	})
}

func secretWords(secret *serverv1.Secret) error {
	err := errors.Join(word(&secret.State), word(&secret.Expiry))
	if secret.StateReason != nil {
		err = errors.Join(err, word(secret.StateReason))
	}

	return err
}

func profileWords(profile *serverv1.LLMProfile) error {
	err := listed(&profile.State)
	if profile.StateReason != nil {
		err = errors.Join(err, listed(profile.StateReason))
	}

	return err
}
