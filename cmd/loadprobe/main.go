package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type sample struct {
	id     int
	status int
	millis float64
}

func main() {
	if len(os.Args) < 2 {
		fatal("go run ./cmd/loadprobe http://127.0.0.1:8080 [100] [2]")
	}
	base, err := url.Parse(os.Args[1])
	if err != nil {
		fatal(err.Error())
	}
	host := strings.Trim(base.Hostname(), "[]")
	if base.Scheme != "http" || base.User != nil || base.RawQuery != "" || base.Fragment != "" ||
		(base.Path != "" && base.Path != "/") ||
		(host != "127.0.0.1" && host != "localhost" && host != "::1") {
		fatal("Разрешён только локальный учебный HTTP-стенд")
	}
	total, threads := 100, 2
	if len(os.Args) > 2 {
		total, err = strconv.Atoi(os.Args[2])
		if err != nil {
			fatal(err.Error())
		}
	}
	if len(os.Args) > 3 {
		threads, err = strconv.Atoi(os.Args[3])
		if err != nil {
			fatal(err.Error())
		}
	}
	if total < 10 || total > 200 || threads < 1 || threads > 4 {
		fatal("Запросы 10..200, пользователи 1..4")
	}

	target, err := base.Parse("/api/orders")
	if err != nil {
		fatal(err.Error())
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	for i := 0; i < 5; i++ {
		warmup, err := http.NewRequest(http.MethodGet, target.String(), nil)
		if err != nil {
			fatal(err.Error())
		}
		warmup.Header.Set("Authorization", "Bearer student-alice")
		resp, err := client.Do(warmup)
		if err != nil {
			fatal("Прогрев не прошёл: " + err.Error())
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			fatal(fmt.Sprintf("Прогрев не прошёл: %d", resp.StatusCode))
		}
	}

	out := fmt.Sprintf("artifacts/load_%d", time.Now().UnixMilli())
	if err := os.MkdirAll(out, 0o755); err != nil {
		fatal(err.Error())
	}

	var mu sync.Mutex
	samples := make([]sample, 0, total)
	var sequence int
	start := time.Now()
	deadline := start.Add(30 * time.Second)
	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				mu.Lock()
				sequence++
				id := sequence
				mu.Unlock()
				if id > total {
					return
				}
				before := time.Now()
				status := 0
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
				if err == nil {
					req.Header.Set("Authorization", "Bearer student-alice")
					resp, err := client.Do(req)
					if err == nil {
						status = resp.StatusCode
						_, _ = io.Copy(io.Discard, resp.Body)
						resp.Body.Close()
					}
				}
				cancel()
				mu.Lock()
				samples = append(samples, sample{id: id, status: status, millis: float64(time.Since(before).Nanoseconds()) / 1e6})
				mu.Unlock()
				time.Sleep(100 * time.Millisecond)
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start).Seconds()

	sort.Slice(samples, func(i, j int) bool { return samples[i].id < samples[j].id })
	latency := make([]float64, len(samples))
	errorsN := 0
	var csv strings.Builder
	csv.WriteString("request,status,milliseconds\n")
	for i, s := range samples {
		latency[i] = s.millis
		if s.status != 200 {
			errorsN++
		}
		fmt.Fprintf(&csv, "%d,%d,%.3f\n", s.id, s.status, s.millis)
	}
	sort.Float64s(latency)
	p95 := math.NaN()
	if len(latency) > 0 {
		p95 = latency[int(math.Ceil(float64(len(latency))*0.95))-1]
	}
	errorRate := math.NaN()
	rps := math.NaN()
	if len(samples) > 0 {
		errorRate = float64(errorsN) / float64(len(samples))
		rps = float64(len(samples)) / elapsed
	}
	summary := fmt.Sprintf("requests=%d\nerrors=%d\nerror_rate=%.5f\nseconds=%.3f\nrps=%.3f\np95_all_ms=%.3f\nusers=%d\npacing_ms=100\nwarmup_excluded=5\ntimeout_seconds=3\n",
		len(samples), errorsN, errorRate, elapsed, rps, p95, threads)
	if err := os.WriteFile(out+"/requests.csv", []byte(csv.String()), 0o644); err != nil {
		fatal(err.Error())
	}
	if err := os.WriteFile(out+"/summary.properties", []byte(summary), 0o644); err != nil {
		fatal(err.Error())
	}
	abs, _ := os.Getwd()
	fmt.Printf("%s\n%s", filepath.Join(abs, filepath.FromSlash(out)), summary)
	if len(samples) == 0 || errorsN > 0 {
		os.Exit(1)
	}
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
