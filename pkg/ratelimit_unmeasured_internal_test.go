// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pkg

import (
	"io"
	"math"
	"net/http"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"
)

// scrapeRemaining reads the rate-limit gauge from the default registry. Reading
// the exported series — not the struct — is what makes the assertion about what
// Prometheus sees, rather than about a setter having been called.
func scrapeRemaining() (float64, bool) {
	families, err := prometheus.DefaultGatherer.Gather()
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	for _, mf := range families {
		if mf.GetName() != "github_build_watcher_rate_limit_remaining" {
			continue
		}
		metrics := mf.GetMetric()
		ExpectWithOffset(1, metrics).To(HaveLen(1))
		return metrics[0].GetGauge().GetValue(), true
	}
	return 0, false
}

// rateResponse builds a core-bucket response. An empty remaining omits the
// header, which is the shape a throttled response arrives in.
func rateResponse(status int, remaining string) *http.Response {
	resp := &http.Response{
		StatusCode: status,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader("")),
	}
	resp.Header.Set("X-RateLimit-Resource", "core")
	if remaining != "" {
		resp.Header.Set("X-RateLimit-Remaining", remaining)
	}
	return resp
}

var _ = Describe("rate-limit gauge", func() {
	BeforeEach(func() {
		buildRateLimitRemaining.Set(0)
	})

	AfterEach(func() {
		buildRateLimitRemaining.Set(0)
	})

	It("exports NaN while unmeasured", func() {
		(&buildPrometheusMetrics{}).SetRateLimitUnmeasured()

		value, found := scrapeRemaining()
		Expect(found).To(BeTrue())
		Expect(math.IsNaN(value)).To(BeTrue())
	})

	It("exports a measured zero as zero, not NaN", func() {
		(&buildPrometheusMetrics{}).SetRateLimitRemaining(0)

		value, found := scrapeRemaining()
		Expect(found).To(BeTrue())
		Expect(math.IsNaN(value)).To(BeFalse())
		Expect(value).To(Equal(0.0))
	})

	It("exports a measured reading", func() {
		(&buildPrometheusMetrics{}).SetRateLimitRemaining(42)

		value, found := scrapeRemaining()
		Expect(found).To(BeTrue())
		Expect(value).To(Equal(42.0))
	})
})

var _ = Describe("githubClient rate-limit measurement", func() {
	newTransport := func(c *githubClient, response *http.Response) *rateCapturingTransport {
		return &rateCapturingTransport{
			inner: roundTripFunc(
				func(*http.Request) (*http.Response, error) { return response, nil },
			),
			set:      c.setRateRemaining,
			recorder: NewGitHubAPIRecorder(freshLabels()),
		}
	}

	It("reports unmeasured before any core-bucket header", func() {
		c := &githubClient{}

		remaining, measured := c.RateLimitRemaining()
		Expect(measured).To(BeFalse())
		Expect(remaining).To(Equal(0))
	})

	It("retains the last reading across a header-less 429", func() {
		c := &githubClient{}
		request, err := http.NewRequest(
			http.MethodGet,
			"https://api.github.com/repos/o/r",
			nil,
		)
		Expect(err).NotTo(HaveOccurred())

		_, err = newTransport(c, rateResponse(http.StatusOK, "4900")).RoundTrip(request)
		Expect(err).NotTo(HaveOccurred())

		_, err = newTransport(c, rateResponse(http.StatusTooManyRequests, "")).RoundTrip(request)
		Expect(err).NotTo(HaveOccurred())

		remaining, measured := c.RateLimitRemaining()
		Expect(measured).To(BeTrue())
		Expect(remaining).To(Equal(4900))
	})
})
