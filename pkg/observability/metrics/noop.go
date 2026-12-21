package metrics

import "github.com/prometheus/client_golang/prometheus"

// noopClient is a no-op metrics client
type noopClient struct{}

func (n *noopClient) IncrementCounter(name string, labels map[string]string)                {}
func (n *noopClient) IncrementCounterBy(name string, value float64, labels map[string]string) {}
func (n *noopClient) SetGauge(name string, value float64, labels map[string]string)         {}
func (n *noopClient) IncGauge(name string, labels map[string]string)                        {}
func (n *noopClient) DecGauge(name string, labels map[string]string)                        {}
func (n *noopClient) ObserveHistogram(name string, value float64, labels map[string]string) {}
func (n *noopClient) ObserveSummary(name string, value float64, labels map[string]string)   {}
func (n *noopClient) GetRegistry() *prometheus.Registry                                     { return nil }
