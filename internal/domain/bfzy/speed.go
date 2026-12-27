package bfzy

import (
	"cmp"
	"slices"
	"time"
)

const LineCount = 11

type LineResult struct {
	ID           int
	Milliseconds int64
	Failure      string
}

type SpeedReport struct {
	MeasuredAt time.Time
	Ranked     []LineResult
}

// 排名按耗时升序，同速时优先主站，再按备用站编号排序。失败项不参与推荐。
func (r *SpeedReport) Rank() {
	slices.SortFunc(r.Ranked, func(a, b LineResult) int {
		if (a.Failure == "") != (b.Failure == "") {
			if a.Failure == "" {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Milliseconds, b.Milliseconds), cmp.Compare(a.ID, b.ID))
	})
}

func (r SpeedReport) FastestURL() string {
	if len(r.Ranked) == 0 || r.Ranked[0].Failure != "" {
		return ""
	}
	return LineURL(r.Ranked[0].ID)
}
