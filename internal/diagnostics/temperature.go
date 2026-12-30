package diagnostics

import (
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"io/fs"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxSensors = 128

func sensorLabel(root fs.FS, path, fallback string) string {
	text, err := readBounded(root, path)
	text = strings.TrimSpace(text)
	if err != nil || text == "" || len(text) > 128 {
		return fallback
	}
	return text
}

func sensorLimit(root fs.FS, path string) *float64 {
	raw, err := readBounded(root, path)
	if err != nil {
		return nil
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	n /= 1000
	if err != nil || !validTemperature(n) {
		return nil
	}
	return &n
}

func validTemperature(n float64) bool {
	return !math.IsNaN(n) && !math.IsInf(n, 0) && n >= -50 && n <= 200
}

func thermalLimits(root fs.FS, base string) (high, critical *float64) {
	entries, _ := fs.ReadDir(root, base)
	for _, entry := range entries {
		stem, ok := strings.CutSuffix(entry.Name(), "_type")
		if !ok || !strings.HasPrefix(stem, "trip_point_") {
			continue
		}
		kind := sensorLabel(root, base+"/"+entry.Name(), "")
		limit := sensorLimit(root, base+"/"+stem+"_temp")
		if limit == nil {
			continue
		}
		if kind == "critical" && (critical == nil || *limit < *critical) {
			critical = limit
		} else if (kind == "hot" || kind == "passive") && (high == nil || *limit < *high) {
			high = limit
		}
	}
	return high, critical
}

func hwmonSensors(root fs.FS) []Sensor {
	result := []Sensor{}
	chips, _ := fs.ReadDir(root, "sys/class/hwmon")
	for _, chip := range chips {
		if !strings.HasPrefix(chip.Name(), "hwmon") {
			continue
		}
		base := "sys/class/hwmon/" + chip.Name()
		name := sensorLabel(root, base+"/name", chip.Name())
		entries, _ := fs.ReadDir(root, base)
		for _, entry := range entries {
			stem, ok := strings.CutSuffix(entry.Name(), "_input")
			if !ok || !strings.HasPrefix(stem, "temp") {
				continue
			}
			if fault, _ := readBounded(root, base+"/"+stem+"_fault"); strings.TrimSpace(fault) == "1" {
				continue
			}
			value := sensorLimit(root, base+"/"+entry.Name())
			if value == nil {
				continue
			}
			label := sensorLabel(root, base+"/"+stem+"_label", stem)
			result = append(result, Sensor{Name: name + " · " + chip.Name() + " · " + label, Celsius: *value,
				HighCelsius: sensorLimit(root, base+"/"+stem+"_max"), CriticalCelsius: sensorLimit(root, base+"/"+stem+"_crit")})
			if len(result) == maxSensors {
				return result
			}
		}
	}
	return result
}

// Bound stdout even if a driver emits malformed output; never log stderr.
type temperatureOutput struct{ buffer bytes.Buffer }

func (b *temperatureOutput) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > 64*1024 {
		return 0, invalid
	}
	return b.buffer.Write(p)
}

func queryNvidia(ctx context.Context) ([]Sensor, error) {
	command := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=index,name,temperature.gpu", "--format=csv,noheader,nounits")
	var output temperatureOutput
	command.Stdout = &output
	command.Stderr = io.Discard
	command.WaitDelay = time.Second
	if err := command.Run(); err != nil {
		return nil, err
	}
	return parseNvidia(output.buffer.String()), nil
}

func parseNvidia(text string) []Sensor {
	result := []Sensor{}
	reader := csv.NewReader(strings.NewReader(text))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1
	for len(result) < maxSensors {
		row, err := reader.Read()
		if err != nil {
			break
		}
		if len(row) != 3 {
			continue
		}
		index, indexErr := strconv.ParseUint(strings.TrimSpace(row[0]), 10, 32)
		n, tempErr := strconv.ParseFloat(strings.TrimSpace(row[2]), 64)
		if indexErr != nil || tempErr != nil || !validTemperature(n) {
			continue
		}
		name := strings.TrimSpace(row[1])
		if len(name) > 128 {
			continue
		}
		result = append(result, Sensor{Name: "GPU " + strconv.FormatUint(index, 10) + " · " + name, Celsius: n})
	}
	return result
}

type temperatureCache struct {
	mu      sync.Mutex
	query   func(context.Context) ([]Sensor, error)
	clock   func() time.Time
	last    time.Time
	reading Metric
	running bool
}

var gpuTemperatures = &temperatureCache{query: queryNvidia, clock: time.Now}

func (c *temperatureCache) snapshot() Metric {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock().UTC()
	if !c.running && (c.last.IsZero() || now.Sub(c.last) >= 5*time.Second) {
		c.last, c.running = now, true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			values, err := c.query(ctx)
			if len(values) == 0 {
				err = invalid
			}
			c.mu.Lock()
			defer c.mu.Unlock()
			c.reading = observed(c.clock().UTC(), "nvidia-smi", values, err)
			c.running = false
		}()
	}
	if c.reading.Timestamp.IsZero() || now.Sub(c.reading.Timestamp) > 15*time.Second {
		return unavailable(now, "nvidia-smi", "sensors unavailable or awaiting sample")
	}
	result := c.reading
	if values, ok := result.Value.([]Sensor); ok {
		result.Value = append([]Sensor(nil), values...)
	}
	return result
}

func withGPUTemperatures(host Metric) Metric {
	return mergeTemperatures(host, gpuTemperatures.snapshot())
}

func mergeTemperatures(host, gpu Metric) Metric {
	if gpu.State != "real" {
		return host
	}
	values := append([]Sensor(nil), gpu.Value.([]Sensor)...)
	if host.State == "real" {
		hostValues := host.Value.([]Sensor)
		budget := maxSensors - len(values)
		if len(hostValues) > budget {
			hostValues = hostValues[:budget]
		}
		values = append(append([]Sensor(nil), hostValues...), values...)
	}
	return observed(gpu.Timestamp, host.Source+" + nvidia-smi", values, nil)
}
