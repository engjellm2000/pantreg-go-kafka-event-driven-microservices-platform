package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type result struct {
	duration time.Duration
	status   int
	err      error
}

func main() {
	baseURL := flag.String("url", "http://localhost:8080", "base URL of the ShopClass gateway")
	path := flag.String("path", "/v1/products?limit=24&offset=0", "public endpoint path to request")
	requestCount := flag.Int("requests", 200, "total requests to issue")
	concurrency := flag.Int("concurrency", 20, "maximum concurrent requests")
	flag.Parse()
	if *requestCount < 1 || *concurrency < 1 {
		fmt.Fprintln(os.Stderr, "requests and concurrency must be positive")
		os.Exit(2)
	}

	target := strings.TrimRight(*baseURL, "/") + "/" + strings.TrimLeft(*path, "/")
	transport := &http.Transport{
		MaxIdleConns:        *concurrency,
		MaxIdleConnsPerHost: *concurrency,
		MaxConnsPerHost:     *concurrency,
		IdleConnTimeout:     30 * time.Second,
	}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	defer transport.CloseIdleConnections()

	jobs := make(chan struct{})
	results := make(chan result, *requestCount)
	var workers sync.WaitGroup
	for i := 0; i < *concurrency; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range jobs {
				started := time.Now()
				response, err := client.Get(target)
				if err != nil {
					results <- result{duration: time.Since(started), err: err}
					continue
				}
				_, _ = io.Copy(io.Discard, response.Body)
				_ = response.Body.Close()
				results <- result{duration: time.Since(started), status: response.StatusCode}
			}
		}()
	}

	started := time.Now()
	go func() {
		for i := 0; i < *requestCount; i++ {
			jobs <- struct{}{}
		}
		close(jobs)
	}()
	go func() {
		workers.Wait()
		close(results)
	}()

	latencies := make([]time.Duration, 0, *requestCount)
	statuses := make(map[int]int)
	failures := 0
	for response := range results {
		latencies = append(latencies, response.duration)
		if response.err != nil || response.status < http.StatusOK || response.status >= http.StatusMultipleChoices {
			failures++
			continue
		}
		statuses[response.status]++
	}
	elapsed := time.Since(started)
	if len(latencies) == 0 {
		fmt.Fprintln(os.Stderr, "no requests completed")
		os.Exit(1)
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	fmt.Printf("endpoint=%s requests=%d concurrency=%d elapsed=%s throughput=%.1f req/s\n",
		target, len(latencies), *concurrency, elapsed.Round(time.Millisecond),
		float64(len(latencies))/elapsed.Seconds())
	fmt.Printf("latency p50=%s p95=%s p99=%s\n",
		percentile(latencies, 0.50).Round(time.Millisecond),
		percentile(latencies, 0.95).Round(time.Millisecond),
		percentile(latencies, 0.99).Round(time.Millisecond))
	fmt.Printf("status_counts=%v failures=%d\n", statuses, failures)
	if failures > 0 {
		os.Exit(1)
	}
}

func percentile(sorted []time.Duration, fraction float64) time.Duration {
	index := int(float64(len(sorted))*fraction+0.999999) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}
