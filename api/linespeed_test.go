package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"local/puffpin/internal/domain/bfzy"
	"local/puffpin/internal/usecase/linespeed"
)

type speedMemory struct{ report bfzy.SpeedReport }

func (m *speedMemory) Load() (bfzy.SpeedReport, error) { return m.report, nil }
func (m *speedMemory) Save(r bfzy.SpeedReport) error   { m.report = r; return nil }

func testLineSpeed() *linespeed.Service {
	return linespeed.New(func(_ context.Context, target string) (time.Duration, error) {
		if target == "https://bfzy.tv/" {
			return 0, context.DeadlineExceeded
		}
		return 123 * time.Millisecond, nil
	}, &speedMemory{})
}

func TestSharedSpeedReport(t *testing.T) {
	service := testLineSpeed()
	engine := NewRouter(http.NotFoundHandler(), Deps{LineSpeed: service})
	for i := range bfzy.LineCount {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, newTestRequest(http.MethodPost, "/api/bf/speed/"+strconv.Itoa(i)+"?run=test", nil))
		if rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, newTestRequest(http.MethodGet, "/api/bf/speed", nil))
	var report speedDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.MeasuredAt == nil || report.FastestURL != "http://bfzy1.tv/" || len(report.Results) != 11 || report.Results[0].Ms == nil || *report.Results[0].Ms != 123 || report.Results[10].Ms != nil || report.Results[10].Failure != "连接超时" {
		t.Fatal(rec.Body.String())
	}
}

func TestSpeedResults(t *testing.T) {
	engine := NewRouter(http.NotFoundHandler(), Deps{LineSpeed: testLineSpeed()})
	for id, want := range map[string]string{"0": `{"failure":"连接超时"}`, "10": `{"ms":123}`} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, newTestRequest(http.MethodPost, "/api/bf/speed/"+id, nil))
		if rec.Code != 200 || rec.Body.String() != want {
			t.Errorf("线路 %s: %d %s", id, rec.Code, rec.Body.String())
		}
	}
}
