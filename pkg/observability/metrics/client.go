package metrics

import (
	"fmt"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Client defines the metrics client interface
type Client interface {
	// Counters
	IncrementCounter(name string, labels map[string]string)
	IncrementCounterBy(name string, value float64, labels map[string]string)

	// Gauges
	SetGauge(name string, value float64, labels map[string]string)
	IncGauge(name string, labels map[string]string)
	DecGauge(name string, labels map[string]string)

	// Histograms
	ObserveHistogram(name string, value float64, labels map[string]string)

	// Summaries
	ObserveSummary(name string, value float64, labels map[string]string)

	// Registry
	GetRegistry() *prometheus.Registry
}

// Config represents metrics configuration
type Config struct {
	Namespace string // e.g., "texau"
	Subsystem string // e.g., "backend", "workflow"
	Enabled   bool
}

// client implements the Client interface
type client struct {
	config     Config
	registry   *prometheus.Registry
	counters   map[string]*prometheus.CounterVec
	gauges     map[string]*prometheus.GaugeVec
	histograms map[string]*prometheus.HistogramVec
	summaries  map[string]*prometheus.SummaryVec
	mu         sync.RWMutex
}

// NewClient creates a new metrics client
func NewClient(cfg Config) Client {
	if !cfg.Enabled {
		return &noopClient{}
	}

	return &client{
		config:     cfg,
		registry:   prometheus.NewRegistry(),
		counters:   make(map[string]*prometheus.CounterVec),
		gauges:     make(map[string]*prometheus.GaugeVec),
		histograms: make(map[string]*prometheus.HistogramVec),
		summaries:  make(map[string]*prometheus.SummaryVec),
	}
}

// IncrementCounter increments a counter by 1
func (c *client) IncrementCounter(name string, labels map[string]string) {
	c.IncrementCounterBy(name, 1, labels)
}

// IncrementCounterBy increments a counter by a specific value
func (c *client) IncrementCounterBy(name string, value float64, labels map[string]string) {
	counter := c.getOrCreateCounter(name, labels)
	counter.With(prometheus.Labels(labels)).Add(value)
}

// SetGauge sets a gauge to a specific value
func (c *client) SetGauge(name string, value float64, labels map[string]string) {
	gauge := c.getOrCreateGauge(name, labels)
	gauge.With(prometheus.Labels(labels)).Set(value)
}

// IncGauge increments a gauge by 1
func (c *client) IncGauge(name string, labels map[string]string) {
	gauge := c.getOrCreateGauge(name, labels)
	gauge.With(prometheus.Labels(labels)).Inc()
}

// DecGauge decrements a gauge by 1
func (c *client) DecGauge(name string, labels map[string]string) {
	gauge := c.getOrCreateGauge(name, labels)
	gauge.With(prometheus.Labels(labels)).Dec()
}

// ObserveHistogram observes a value in a histogram
func (c *client) ObserveHistogram(name string, value float64, labels map[string]string) {
	histogram := c.getOrCreateHistogram(name, labels)
	histogram.With(prometheus.Labels(labels)).Observe(value)
}

// ObserveSummary observes a value in a summary
func (c *client) ObserveSummary(name string, value float64, labels map[string]string) {
	summary := c.getOrCreateSummary(name, labels)
	summary.With(prometheus.Labels(labels)).Observe(value)
}

// GetRegistry returns the Prometheus registry
func (c *client) GetRegistry() *prometheus.Registry {
	return c.registry
}

// getOrCreateCounter gets or creates a counter
func (c *client) getOrCreateCounter(name string, labels map[string]string) *prometheus.CounterVec {
	c.mu.RLock()
	if counter, exists := c.counters[name]; exists {
		c.mu.RUnlock()
		return counter
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double-check after acquiring write lock
	if counter, exists := c.counters[name]; exists {
		return counter
	}

	labelNames := getLabelNames(labels)
	counter := promauto.With(c.registry).NewCounterVec(
		prometheus.CounterOpts{
			Namespace: c.config.Namespace,
			Subsystem: c.config.Subsystem,
			Name:      name,
			Help:      fmt.Sprintf("Counter for %s", name),
		},
		labelNames,
	)

	c.counters[name] = counter
	return counter
}

// getOrCreateGauge gets or creates a gauge
func (c *client) getOrCreateGauge(name string, labels map[string]string) *prometheus.GaugeVec {
	c.mu.RLock()
	if gauge, exists := c.gauges[name]; exists {
		c.mu.RUnlock()
		return gauge
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double-check after acquiring write lock
	if gauge, exists := c.gauges[name]; exists {
		return gauge
	}

	labelNames := getLabelNames(labels)
	gauge := promauto.With(c.registry).NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: c.config.Namespace,
			Subsystem: c.config.Subsystem,
			Name:      name,
			Help:      fmt.Sprintf("Gauge for %s", name),
		},
		labelNames,
	)

	c.gauges[name] = gauge
	return gauge
}

// getOrCreateHistogram gets or creates a histogram
func (c *client) getOrCreateHistogram(name string, labels map[string]string) *prometheus.HistogramVec {
	c.mu.RLock()
	if histogram, exists := c.histograms[name]; exists {
		c.mu.RUnlock()
		return histogram
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double-check after acquiring write lock
	if histogram, exists := c.histograms[name]; exists {
		return histogram
	}

	labelNames := getLabelNames(labels)
	histogram := promauto.With(c.registry).NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: c.config.Namespace,
			Subsystem: c.config.Subsystem,
			Name:      name,
			Help:      fmt.Sprintf("Histogram for %s", name),
			Buckets:   prometheus.DefBuckets,
		},
		labelNames,
	)

	c.histograms[name] = histogram
	return histogram
}

// getOrCreateSummary gets or creates a summary
func (c *client) getOrCreateSummary(name string, labels map[string]string) *prometheus.SummaryVec {
	c.mu.RLock()
	if summary, exists := c.summaries[name]; exists {
		c.mu.RUnlock()
		return summary
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double-check after acquiring write lock
	if summary, exists := c.summaries[name]; exists {
		return summary
	}

	labelNames := getLabelNames(labels)
	summary := promauto.With(c.registry).NewSummaryVec(
		prometheus.SummaryOpts{
			Namespace: c.config.Namespace,
			Subsystem: c.config.Subsystem,
			Name:      name,
			Help:      fmt.Sprintf("Summary for %s", name),
		},
		labelNames,
	)

	c.summaries[name] = summary
	return summary
}

// getLabelNames extracts label names from a label map
func getLabelNames(labels map[string]string) []string {
	names := make([]string, 0, len(labels))
	for k := range labels {
		names = append(names, k)
	}
	return names
}
