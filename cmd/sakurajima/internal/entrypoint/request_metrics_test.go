package entrypoint

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func TestMetricMethod(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ method, want string }{
		{"GET", "GET"}, {"PATCH", "PATCH"}, {"get", "OTHER"}, {"CUSTOM", "OTHER"}, {"", "OTHER"},
	} {
		t.Run(tt.method, func(t *testing.T) {
			if got := metricMethod(tt.method); got != tt.want {
				t.Fatalf("metricMethod(%q) = %q, want %q", tt.method, got, tt.want)
			}
		})
	}
}

func TestRequestMetrics(t *testing.T) {
	const host = "metrics.example.org"
	defer requestsPerDomain.DeletePartialMatch(prometheus.Labels{"domain": host})
	defer responseTime.DeleteLabelValues(host)
	rtr := &Router{routes: map[string]http.Handler{host: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	})}}
	start := time.Now()
	for _, method := range []string{"CUSTOM", "OTHER-CUSTOM"} {
		rtr.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, "https://"+host+"/", nil))
	}
	elapsed := time.Since(start).Seconds()
	reg := prometheus.NewRegistry()
	reg.MustRegister(requestsPerDomain, responseTime)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var requests, duration bool
	for _, f := range families {
		for _, m := range f.GetMetric() {
			labels := map[string]string{}
			for _, label := range m.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			if labels["domain"] != host {
				continue
			}
			switch f.GetName() {
			case "techaro_sakurajima_requests_total":
				requests = labels["method"] == "OTHER" && labels["response_code"] == "204" && m.GetCounter().GetValue() == 2
			case "techaro_sakurajima_request_duration_seconds":
				h := m.GetHistogram()
				duration = h.GetSampleCount() == 2 && h.GetSampleSum() >= 0.004 && h.GetSampleSum() <= elapsed
			}
		}
	}
	if !requests || !duration {
		t.Fatalf("invalid request metrics (requests valid=%v, duration valid=%v)", requests, duration)
	}
}
