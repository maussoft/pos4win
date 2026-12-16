//go:build !windows

package device

// NewSystem has no spooler outside Windows; only virtual printers exist.
func NewSystem() Printers { return nil }
