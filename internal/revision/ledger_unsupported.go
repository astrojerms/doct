//go:build !linux && !darwin

package revision

import "errors"

func (SyncHistory) Planned() error { return errors.ErrUnsupported }

func (SyncHistory) Prepare([]byte, []byte) error { return errors.ErrUnsupported }
func (SyncHistory) Check() error                 { return errors.ErrUnsupported }
func (SyncHistory) Finish(bool) error            { return errors.ErrUnsupported }

func openLedger(binding) (*ledger, error) { return nil, errors.ErrUnsupported }
func (*ledger) checkWritable() error      { return errors.ErrUnsupported }
func (*ledger) get(string) (Entry, snapshot, error) {
	return Entry{}, snapshot{}, errors.ErrUnsupported
}
func (*ledger) commit(*snapshot, snapshot, string, func(func() error) (bool, error)) (Entry, error) {
	return Entry{}, errors.ErrUnsupported
}
