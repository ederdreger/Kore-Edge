package diagnostics

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func TestHwmonTemperaturesAndLimits(t *testing.T) {
	root := fstest.MapFS{
		"sys/class/hwmon/hwmon0/name":        {Data: []byte("coretemp\n")},
		"sys/class/hwmon/hwmon0/temp1_input": {Data: []byte("61250")},
		"sys/class/hwmon/hwmon0/temp1_label": {Data: []byte("Package id 0")},
		"sys/class/hwmon/hwmon0/temp1_max":   {Data: []byte("85000")},
		"sys/class/hwmon/hwmon0/temp1_crit":  {Data: []byte("100000")},
		"sys/class/hwmon/hwmon0/temp2_input": {Data: []byte("NaN")},
		"sys/class/hwmon/hwmon0/temp3_input": {Data: []byte("-273150")},
		"sys/class/hwmon/hwmon0/temp4_input": {Data: []byte("55000")},
		"sys/class/hwmon/hwmon0/temp4_fault": {Data: []byte("1")},
		"sys/class/hwmon/hwmon1/temp1_input": {Data: []byte("42000")},
	}
	values, err := sensors(root)
	if err != nil || len(values) != 2 {
		t.Fatalf("sensors: %+v %v", values, err)
	}
	if values[0].Celsius != 61.25 || *values[0].HighCelsius != 85 || *values[0].CriticalCelsius != 100 || !strings.Contains(values[0].Name, "Package id 0") {
		t.Fatalf("invalid limits: %+v", values[0])
	}
	if values[1].Celsius != 42 || values[1].HighCelsius != nil {
		t.Fatal("missing limit must not become zero")
	}
}

func TestThermalFallbackAndTrips(t *testing.T) {
	root := fstest.MapFS{
		"sys/class/thermal/thermal_zone0/temp":              {Data: []byte("42000")},
		"sys/class/thermal/thermal_zone0/type":              {Data: []byte("x86_pkg_temp")},
		"sys/class/thermal/thermal_zone0/trip_point_0_type": {Data: []byte("passive")},
		"sys/class/thermal/thermal_zone0/trip_point_0_temp": {Data: []byte("85000")},
		"sys/class/thermal/thermal_zone0/trip_point_1_type": {Data: []byte("critical")},
		"sys/class/thermal/thermal_zone0/trip_point_1_temp": {Data: []byte("100000")},
		"sys/class/hwmon/hwmon0/temp1_input":                {Data: []byte("bad")},
	}
	values, err := sensors(root)
	if err != nil || len(values) != 1 || values[0].Celsius != 42 || *values[0].HighCelsius != 85 || *values[0].CriticalCelsius != 100 {
		t.Fatalf("fallback failed: %+v %v", values, err)
	}
	root["sys/class/thermal/thermal_zone0/temp"] = &fstest.MapFile{Data: []byte("-273150")}
	if _, err := sensors(root); err == nil {
		t.Fatal("invalid reading was accepted")
	}
}

func TestSensorCountAndNvidiaParsing(t *testing.T) {
	root := fstest.MapFS{}
	for i := 0; i < 150; i++ {
		root[fmt.Sprintf("sys/class/hwmon/hwmon0/temp%d_input", i)] = &fstest.MapFile{Data: []byte("50000")}
	}
	values, err := sensors(root)
	if err != nil || len(values) != maxSensors {
		t.Fatal("sensor bound failed")
	}
	gpu := parseNvidia("0, NVIDIA GTX 1660, 61\n1, NVIDIA RTX, 82\n2, Unknown, N/A\n3, Bad, NaN\n4, Bad, -273\nbad\n")
	if len(gpu) != 2 || gpu[1].Celsius != 82 || gpu[0].Name != "GPU 0 · NVIDIA GTX 1660" || gpu[0].HighCelsius != nil {
		t.Fatalf("GPU readings: %+v", gpu)
	}
	var output temperatureOutput
	if _, err := output.Write(make([]byte, 64*1024+1)); err == nil {
		t.Fatal("unbounded NVIDIA output")
	}
}

func waitTemperatureCache(t *testing.T, cache *temperatureCache) {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		cache.mu.Lock()
		running := cache.running
		cache.mu.Unlock()
		if !running {
			return
		}
		select {
		case <-deadline:
			t.Fatal("temperature worker did not finish")
		case <-time.After(time.Millisecond):
		}
	}
}

func TestGPUFailurePreservesHostAndGPUOnlyIsReal(t *testing.T) {
	now := time.Now().UTC()
	host := observed(now, "hwmon", []Sensor{{Name: "CPU", Celsius: 50}}, nil)
	missing := unavailable(now, "nvidia-smi", "driver missing")
	if result := mergeTemperatures(host, missing); result.State != "real" || result.Value.([]Sensor)[0].Name != "CPU" {
		t.Fatal("GPU failure removed host sensors")
	}
	gpu := observed(now.Add(-5*time.Second), "nvidia-smi", []Sensor{{Name: "GPU 0", Celsius: 61}}, nil)
	result := mergeTemperatures(unavailable(now, "linux", "unsupported"), gpu)
	if result.State != "real" || len(result.Value.([]Sensor)) != 1 || !result.Timestamp.Equal(gpu.Timestamp) {
		t.Fatal("GPU-only host lost its reading or sample age")
	}
	hostValues := make([]Sensor, maxSensors)
	host = observed(now, "hwmon", hostValues, nil)
	result = mergeTemperatures(host, gpu)
	values := result.Value.([]Sensor)
	if len(values) != maxSensors || values[maxSensors-1].Name != "GPU 0" {
		t.Fatal("host sensor limit hid NVIDIA")
	}
}

func TestTemperatureCacheNonblockingConcurrentAndFailure(t *testing.T) {
	var seconds atomic.Int64
	seconds.Store(1000)
	var calls atomic.Int64
	entered, release := make(chan struct{}), make(chan struct{})
	cache := &temperatureCache{clock: func() time.Time { return time.Unix(seconds.Load(), 0) },
		query: func(ctx context.Context) ([]Sensor, error) {
			if _, ok := ctx.Deadline(); !ok {
				return nil, invalid
			}
			if calls.Add(1) > 1 {
				return nil, invalid
			}
			close(entered)
			select {
			case <-release:
				return []Sensor{{Name: "GPU", Celsius: 61}}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}}
	if cache.snapshot().State != "unavailable" {
		t.Fatal("first reading must be unavailable")
	}
	<-entered
	var readers sync.WaitGroup
	for i := 0; i < 32; i++ {
		readers.Add(1)
		go func() { defer readers.Done(); cache.snapshot() }()
	}
	readers.Wait()
	if calls.Load() != 1 {
		t.Fatal("duplicate GPU queries")
	}
	close(release)
	waitTemperatureCache(t, cache)
	reading := cache.snapshot()
	if reading.State != "real" || reading.Value.([]Sensor)[0].Celsius != 61 {
		t.Fatal("missing cached reading")
	}
	reading.Value.([]Sensor)[0].Celsius = 99
	if cache.snapshot().Value.([]Sensor)[0].Celsius != 61 {
		t.Fatal("cache was mutated")
	}
	seconds.Store(1005)
	cache.snapshot()
	waitTemperatureCache(t, cache)
	if cache.snapshot().State != "unavailable" {
		t.Fatal("failed GPU query retained readings")
	}
	seconds.Store(1025)
	if cache.snapshot().State != "unavailable" {
		t.Fatal("expired sample was presented")
	}
	waitTemperatureCache(t, cache)
}
