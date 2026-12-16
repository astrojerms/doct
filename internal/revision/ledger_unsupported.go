//go:build !linux && !darwin

package revision

import "errors"

func openLedger(binding) (*ledger, error) { return nil, errors.ErrUnsupported }
func (*ledger) get(string) (Entry, snapshot, error) {
	return Entry{}, snapshot{}, errors.ErrUnsupported
}
func (*ledger) commit(*snapshot, snapshot, string, func(func() error) (bool, error)) (Entry, error) {
	return Entry{}, errors.ErrUnsupported
}
