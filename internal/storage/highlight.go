package storage

import (
	"fmt"
	"math"

	"mutag/internal/domain"
)

func validateHighlight(h domain.Highlight) error {
	if h.TrackID == "" || math.IsNaN(h.Start) || math.IsNaN(h.End) || math.IsInf(h.Start, 0) || math.IsInf(h.End, 0) || h.Start < 0 || h.End <= h.Start {
		return fmt.Errorf("无效的高光片段")
	}
	return nil
}
