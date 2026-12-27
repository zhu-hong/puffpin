package linespeed

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"local/puffpin/internal/domain/bfzy"
)

type Store struct{ Path string }

type record struct {
	ID           int    `json:"id"`
	Milliseconds int64  `json:"ms,omitempty"`
	Failure      string `json:"failure,omitempty"`
}

type reportFile struct {
	MeasuredAt time.Time `json:"measuredAt"`
	Ranked     []record  `json:"ranked"`
}

func (s Store) Load() (bfzy.SpeedReport, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return bfzy.SpeedReport{}, nil
	}
	if err != nil {
		return bfzy.SpeedReport{}, err
	}
	var file reportFile
	if err := json.Unmarshal(data, &file); err != nil {
		return bfzy.SpeedReport{}, err
	}
	if file.MeasuredAt.IsZero() || len(file.Ranked) != bfzy.LineCount {
		return bfzy.SpeedReport{}, errors.New("测速记录不完整")
	}
	report := bfzy.SpeedReport{MeasuredAt: file.MeasuredAt, Ranked: make([]bfzy.LineResult, len(file.Ranked))}
	var seen [bfzy.LineCount]bool
	for i, r := range file.Ranked {
		if bfzy.LineURL(r.ID) == "" || seen[r.ID] || r.Milliseconds < 0 {
			return bfzy.SpeedReport{}, errors.New("测速记录无效")
		}
		seen[r.ID] = true
		report.Ranked[i] = bfzy.LineResult{ID: r.ID, Milliseconds: r.Milliseconds, Failure: r.Failure}
	}
	report.Rank()
	return report, nil
}

func (s Store) Save(report bfzy.SpeedReport) error {
	file := reportFile{MeasuredAt: report.MeasuredAt, Ranked: make([]record, len(report.Ranked))}
	for i, r := range report.Ranked {
		file.Ranked[i] = record{r.ID, r.Milliseconds, r.Failure}
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "bf-speed-*.tmp")
	if err != nil {
		return err
	}
	// 在同一目录写完并同步后再替换，读取者只能看到完整轮次。
	err = json.NewEncoder(tmp).Encode(file)
	if err == nil {
		err = tmp.Sync()
	}
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), s.Path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}
