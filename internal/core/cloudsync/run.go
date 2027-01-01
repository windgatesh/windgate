package cloudsync

import (
	"context"
	"errors"
	"time"

	"github.com/windgatesh/windgate/internal/core/vault"
)

type Result struct {
	Merged    vault.Data
	Conflicts []Conflict
}

func Run(ctx context.Context, store Store, key Key, device string, local vault.Data, state vault.SyncState, choices Choices) (Result, error) {
	raw, err := store.Load(ctx)

	if errors.Is(err, ErrNoFile) {
		return Result{Merged: local}, push(ctx, store, key, device, local)
	}

	if err != nil {
		return Result{}, err
	}

	remote, err := Unseal(raw, key)

	if err != nil {
		return Result{}, err
	}

	var base vault.Data

	if state.Base != nil {
		base = *state.Base
	}

	result, changed, err := Combine(base, local, remote.Data, remote.Device, choices)

	if err != nil || !changed {
		return result, err
	}

	return result, push(ctx, store, key, device, result.Merged)
}

func Combine(base, local, remote vault.Data, device string, choices Choices) (Result, bool, error) {
	merged, conflicts := Merge(base, local, remote, device)
	merged, conflicts, err := applyChoices(merged, conflicts, choices)

	if err != nil {
		return Result{}, false, err
	}

	return Result{Merged: merged, Conflicts: conflicts}, len(conflicts) == 0 && !sameContent(merged, remote), nil
}

func push(ctx context.Context, store Store, key Key, device string, data vault.Data) error {
	sealed, err := Seal(key, Snapshot{Device: device, Saved: time.Now(), Data: data})

	if err != nil {
		return err
	}

	return store.Save(ctx, sealed)
}

func applyChoices(merged vault.Data, conflicts []Conflict, choices Choices) (vault.Data, []Conflict, error) {
	var open []Conflict

	for _, conflict := range conflicts {
		useRemote, chosen := choices[conflict.Key()]

		if !chosen {
			open = append(open, conflict)
			continue
		}

		resolved, err := Resolve(merged, conflict, useRemote)

		if err != nil {
			return merged, nil, err
		}

		merged = resolved
	}

	return merged, open, nil
}
