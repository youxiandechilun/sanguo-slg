package main

import (
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestDeliveryNetworkSample(t *testing.T) {
	if os.Getenv("SANGUO_TEST_DELIVERY_NETWORK") != "1" {
		t.Skip("set SANGUO_TEST_DELIVERY_NETWORK=1 to collect the isolated network sample")
	}
	upstream := deliveryTarget(t)
	const journeys = 12
	t.Logf("loopback HTTP, loopback TLS reverse proxy for WSS, %d sequential player journeys with duplicate parallel fights", journeys)
	var lock sync.Mutex
	timings := make(map[string][]time.Duration)
	observe := func(label string, elapsed time.Duration) {
		lock.Lock()
		timings[label] = append(timings[label], elapsed)
		lock.Unlock()
	}
	for i := range journeys {
		if !t.Run(fmt.Sprintf("journey-%02d", i+1), func(t *testing.T) {
			runRealFirstCampaign(t, upstream, observe)
		}) {
			t.Fatal("latency sample stopped after a failed player journey")
		}
	}
	labels := make([]string, 0, len(timings))
	for label := range timings {
		labels = append(labels, label)
	}
	slices.Sort(labels)
	for _, label := range labels {
		samples := timings[label]
		slices.Sort(samples)
		percentile := func(percent int) time.Duration { return samples[(percent*len(samples)+99)/100-1] }
		t.Logf("%-60s n=%-3d p50=%-9s p95=%-9s p99=%-9s max=%s", label, len(samples),
			percentile(50).Round(time.Microsecond), percentile(95).Round(time.Microsecond),
			percentile(99).Round(time.Microsecond), samples[len(samples)-1].Round(time.Microsecond))
	}
}
