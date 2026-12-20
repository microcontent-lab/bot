package logx

import (
	"bytes"
	"encoding/json"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// TestFields: Job, Item и Stage кладут в лог свои поля job_id, item_id, stage.
func TestFields(t *testing.T) {
	var buf bytes.Buffer
	core := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&buf), zapcore.InfoLevel)
	l := zap.New(core)
	Stage(Item(Job(l, "j7"), 42), "summarize").Info("готово")
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("лог не разобрался как JSON: %v", err)
	}
	if m["job_id"] != "j7" || m["item_id"] != float64(42) || m["stage"] != "summarize" {
		t.Fatalf("поля не те или отсутствуют: %v", m)
	}
}

// TestParseLevel: понятные уровни читаются, мусор становится info.
func TestParseLevel(t *testing.T) {
	cases := []struct {
		in   string
		want zapcore.Level
	}{
		{in: "debug", want: zapcore.DebugLevel},
		{in: "info", want: zapcore.InfoLevel},
		{in: "warn", want: zapcore.WarnLevel},
		{in: "error", want: zapcore.ErrorLevel},
		{in: "шум", want: zapcore.InfoLevel},
		{in: "", want: zapcore.InfoLevel},
	}
	for _, tc := range cases {
		if got := parseLevel(tc.in); got != tc.want {
			t.Fatalf("parseLevel(%q) = %v, ждал %v", tc.in, got, tc.want)
		}
	}
}
