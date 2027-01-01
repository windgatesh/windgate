package plugin

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/windgatesh/windgate/internal/core/update"
)

const (
	WithdrawnFile   = "withdrawn.json"
	maxReasonLength = 200
)

var (
	ErrWithdrawn  = errors.New("plugin: it was withdrawn from the marketplace")
	ErrWithdrawal = errors.New("plugin: " + WithdrawnFile + " isn't valid")
)

type Withdrawal struct {
	ID      string `json:"id"`
	Through string `json:"through,omitempty"`
	Reason  string `json:"reason"`
}

func (withdrawal Withdrawal) Affects(manifest Manifest) bool {
	return withdrawal.ID == manifest.ID && (withdrawal.Through == "" || !update.Newer(manifest.Version, withdrawal.Through))
}

func (withdrawal Withdrawal) problem() string {
	switch {
	case !ValidID(withdrawal.ID):
		return "id isn't valid"
	case withdrawal.Through != "" && !update.Valid(withdrawal.Through):
		return "through must look like 1.2.3"
	case withdrawal.Reason == "" || cleanText(withdrawal.Reason, maxReasonLength) != withdrawal.Reason:
		return fmt.Sprintf("reason must have 1 to %d characters", maxReasonLength)
	}

	return ""
}

func ParseWithdrawals(data []byte) ([]Withdrawal, error) {
	var list []Withdrawal

	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrWithdrawal, err)
	}

	for _, withdrawal := range list {
		if problem := withdrawal.problem(); problem != "" {
			return nil, fmt.Errorf("%w: %s: %s", ErrWithdrawal, withdrawal.ID, problem)
		}
	}

	return list, nil
}

func withdrawnReason(list []Withdrawal, manifest Manifest) string {
	for _, withdrawal := range list {
		if withdrawal.Affects(manifest) {
			return withdrawal.Reason
		}
	}

	return ""
}

func (manager *Manager) Withdraw(list []Withdrawal) ([]Item, error) {
	manager.work.Lock()
	defer manager.work.Unlock()
	changed, stopped := map[string]string{}, map[string]struct{}{}
	manager.mu.Lock()

	for id, plugin := range manager.all {
		reason := withdrawnReason(list, plugin.manifest)

		if !plugin.saved.Market || reason == plugin.saved.Withdrawn {
			continue
		}

		if reason != "" && plugin.active() {
			stopped[id] = struct{}{}
		}

		plugin.saved.Withdrawn = reason
		changed[id] = reason
	}

	manager.mu.Unlock()

	if len(changed) == 0 {
		return nil, nil
	}

	for id, reason := range changed {
		if reason != "" {
			manager.halt(id)
			continue
		}

		manager.start(id)
	}

	err := manager.saveState()
	manager.changed()
	var items []Item

	for _, item := range manager.Items() {
		if _, ok := stopped[item.Manifest.ID]; ok {
			items = append(items, item)
		}
	}

	return items, err
}
