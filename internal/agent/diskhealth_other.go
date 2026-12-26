//go:build !linux

package agent

import (
	"context"

	"coremon/internal/proto"
)

func findHealth() (disks int, smart bool, pools int) { return 0, false, 0 }

func readPools(context.Context) proto.HealthReport { return proto.HealthReport{} }
