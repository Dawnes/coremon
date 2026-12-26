//go:build !linux

package agent

import "context"

func (w *lldpWatch) loop(context.Context) {}
