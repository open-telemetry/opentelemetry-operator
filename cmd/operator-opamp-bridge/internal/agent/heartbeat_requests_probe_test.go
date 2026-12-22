// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-logr/logr"
	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/watch"
	clientfeatures "k8s.io/client-go/features"
	clientfeaturestesting "k8s.io/client-go/features/testing"
	"k8s.io/client-go/rest"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/operator"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/proxy"
)

const probeCollectorsPath = "/apis/opentelemetry.io/v1beta1/opentelemetrycollectors"

type heartbeatProbeAPI struct {
	collectors []v1beta1.OpenTelemetryCollector
	pods       []corev1.Pod
	podEvents  chan heartbeatProbeEvent
	mu         sync.Mutex
	requests   []heartbeatProbeRequest
}

type heartbeatProbeRequest struct {
	path, selector string
	watch          bool
}

type heartbeatProbeEvent struct {
	Type   watch.EventType `json:"type"`
	Object *corev1.Pod     `json:"object"`
}

type heartbeatProbeClient struct {
	mockOpampClient
	reports chan *protobufs.ComponentHealth
}

func (c *heartbeatProbeClient) SetHealth(health *protobufs.ComponentHealth) error {
	c.reports <- health
	return nil
}

func (api *heartbeatProbeAPI) requestsSince(offset int) []heartbeatProbeRequest {
	api.mu.Lock()
	defer api.mu.Unlock()
	return slices.Clone(api.requests[offset:])
}

func (api *heartbeatProbeAPI) serveWatch(req *http.Request) (*http.Response, error) {
	var events <-chan heartbeatProbeEvent
	switch req.URL.Path {
	case "/api/v1/pods":
		events = api.podEvents
	case probeCollectorsPath:
	default:
		return nil, fmt.Errorf("unexpected watch path %q", req.URL.Path)
	}
	body, writer := io.Pipe()
	go func() {
		defer writer.Close()
		enc := json.NewEncoder(writer)
		for {
			select {
			case <-req.Context().Done():
				return
			case event := <-events:
				if err := enc.Encode(event); err != nil {
					return
				}
			}
		}
	}()
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        http.Header{"Content-Type": {"application/json"}},
		Body:          body,
		ContentLength: -1,
		Request:       req,
	}, nil
}

func (api *heartbeatProbeAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	path := req.URL.Path
	selector := req.URL.Query().Get("labelSelector")
	isWatch := req.URL.Query().Get("watch") == "true"
	api.mu.Lock()
	api.requests = append(api.requests, heartbeatProbeRequest{path: path, selector: selector, watch: isWatch})
	api.mu.Unlock()
	if req.Method != http.MethodGet {
		return nil, fmt.Errorf("unexpected request: %s %s", req.Method, path)
	}
	if isWatch {
		return api.serveWatch(req)
	}
	sel, err := labels.Parse(selector)
	if err != nil {
		return nil, err
	}

	var reply any
	version := metav1.GroupVersionForDiscovery{GroupVersion: v1beta1.GroupVersion.String(), Version: v1beta1.GroupVersion.Version}
	switch path {
	case "/api":
		reply = metav1.APIVersions{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "APIVersions"}, Versions: []string{"v1"}}
	case "/apis":
		reply = metav1.APIGroupList{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "APIGroupList"},
			Groups: []metav1.APIGroup{{
				Name: v1beta1.GroupVersion.Group, Versions: []metav1.GroupVersionForDiscovery{version}, PreferredVersion: version,
			}},
		}
	case "/api/v1":
		reply = metav1.APIResourceList{
			TypeMeta:     metav1.TypeMeta{APIVersion: "v1", Kind: "APIResourceList"},
			GroupVersion: "v1",
			APIResources: []metav1.APIResource{{Name: "pods", Kind: "Pod", Namespaced: true}},
		}
	case "/apis/opentelemetry.io/v1beta1":
		reply = metav1.APIResourceList{
			TypeMeta:     metav1.TypeMeta{APIVersion: "v1", Kind: "APIResourceList"},
			GroupVersion: version.GroupVersion,
			APIResources: []metav1.APIResource{{Name: "opentelemetrycollectors", Kind: "OpenTelemetryCollector", Namespaced: true}},
		}
	case probeCollectorsPath:
		list := &v1beta1.OpenTelemetryCollectorList{
			TypeMeta: metav1.TypeMeta{APIVersion: version.GroupVersion, Kind: "OpenTelemetryCollectorList"},
			ListMeta: metav1.ListMeta{ResourceVersion: "1"},
			Items:    []v1beta1.OpenTelemetryCollector{},
		}
		for _, collector := range api.collectors {
			if sel.Matches(labels.Set(collector.Labels)) {
				list.Items = append(list.Items, collector)
			}
		}
		reply = list
	default:
		namespace := ""
		if path != "/api/v1/pods" {
			namespacedPath, ok := strings.CutPrefix(path, "/api/v1/namespaces/")
			if !ok || !strings.HasSuffix(namespacedPath, "/pods") {
				return nil, fmt.Errorf("unexpected API path %q", path)
			}
			namespace = strings.TrimSuffix(namespacedPath, "/pods")
		}
		list := &corev1.PodList{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "PodList"},
			ListMeta: metav1.ListMeta{ResourceVersion: "1"},
			Items:    []corev1.Pod{},
		}
		for _, pod := range api.pods {
			if (namespace == "" || pod.Namespace == namespace) && sel.Matches(labels.Set(pod.Labels)) {
				list.Items = append(list.Items, pod)
			}
		}
		reply = list
	}
	body, err := json.Marshal(reply)
	if err != nil {
		return nil, err
	}
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        http.Header{"Content-Type": {"application/json"}},
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}, nil
}

func TestIssue4987HeartbeatAPIRequests(t *testing.T) {
	// The API stub serves a LIST followed by a WATCH, without streaming initial events.
	clientfeaturestesting.SetFeatureDuringTest(t, clientfeatures.WatchListClient, false)
	tests := []struct {
		name                         string
		collectors, podsPerCollector int
		bothLabels                   bool
	}{
		{name: "no_collectors"},
		{name: "one_collector_one_pod", collectors: 1, podsPerCollector: 1},
		{name: "one_collector_four_pods", collectors: 1, podsPerCollector: 4},
		{name: "five_collectors_ten_pods", collectors: 5, podsPerCollector: 2},
		{name: "one_collector_matching_both_lists", collectors: 1, podsPerCollector: 1, bothLabels: true},
	}
	for _, tt := range tests {
		for _, mode := range []string{"live", "informer"} {
			t.Run(tt.name+"/"+mode, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					api := &heartbeatProbeAPI{podEvents: make(chan heartbeatProbeEvent, 1)}
					logger := logr.Discard()
					cfg := config.NewConfig(logger)
					cfg.ClusterConfig = &rest.Config{Host: "http://heartbeat.invalid", Transport: api}
					require.Equal(t, 30*time.Second, cfg.HeartbeatInterval)
					startTime := metav1.NewTime(time.Now())
					for i := range tt.collectors {
						name := fmt.Sprintf("collector-%d", i)
						namespace := fmt.Sprintf("ns-%d", i%2)
						collector := v1beta1.OpenTelemetryCollector{ObjectMeta: metav1.ObjectMeta{
							Name: name, Namespace: namespace, Labels: map[string]string{},
						}}
						if i%2 == 0 || tt.bothLabels {
							collector.Labels[operator.ManagedLabelKey] = cfg.Name
						}
						if i%2 == 1 || tt.bothLabels {
							collector.Labels[operator.ReportingLabelKey] = "true"
						}
						collector.Status.Scale.Selector = "probe=" + name
						api.collectors = append(api.collectors, collector)
						for j := range tt.podsPerCollector {
							api.pods = append(api.pods, corev1.Pod{
								TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"},
								ObjectMeta: metav1.ObjectMeta{
									Name: fmt.Sprintf("%s-%d", name, j), Namespace: namespace, Labels: map[string]string{"probe": name}, ResourceVersion: "1",
								},
								Status: corev1.PodStatus{Phase: corev1.PodRunning, StartTime: &startTime},
							})
						}
					}
					kubeClient, err := cfg.GetKubernetesClient()
					require.NoError(t, err)
					require.Empty(t, api.requestsSince(0))
					var opts []operator.ClientOption
					if mode == "informer" {
						cacheCtx, cancelCache := context.WithCancel(t.Context())
						defer cancelCache()
						cache, err := operator.NewHealthCache(logger, cfg.GetRestConfig(), kubeClient)
						require.NoError(t, err)
						require.NoError(t, cache.Start(cacheCtx))
						synctest.Wait()
						var lists, watches, discovery int
						for _, req := range api.requestsSince(0) {
							switch req.path {
							case probeCollectorsPath, "/api/v1/pods":
								if req.watch {
									watches++
								} else {
									lists++
								}
							default:
								discovery++
							}
						}
						t.Logf("initial sync: LIST=%d, WATCH=%d, discovery=%d", lists, watches, discovery)
						require.Equal(t, 2, lists)
						require.Equal(t, 2, watches)
						opts = append(opts, operator.WithHealthReader(cache.Reader()))
					}
					opampClient := &heartbeatProbeClient{reports: make(chan *protobufs.ComponentHealth, 1)}
					applier := operator.NewClient(cfg.Name, logger, kubeClient, cfg.GetComponentsAllowed(), opts...)
					a := NewAgent(logger, applier, cfg, opampClient, proxy.NoopServer{})
					stopped := make(chan struct{})
					go func() {
						defer close(stopped)
						a.runHeartbeat()
					}()
					defer func() {
						a.Shutdown()
						<-stopped
					}()

					wantPodLists := tt.collectors
					if tt.bothLabels {
						wantPodLists++
					}
					for beat := 1; beat <= 3; beat++ {
						pos := len(api.requestsSince(0))
						updated := mode == "informer" && len(api.pods) > 0 && beat >= 2
						if updated && beat == 2 {
							pod := api.pods[0].DeepCopy()
							pod.Status.Phase = corev1.PodFailed
							pod.ResourceVersion = "2"
							api.podEvents <- heartbeatProbeEvent{Type: watch.Modified, Object: pod}
							synctest.Wait()
						}
						time.Sleep(cfg.HeartbeatInterval)
						var report *protobufs.ComponentHealth
						select {
						case report = <-opampClient.reports:
						case <-time.After(time.Second):
							t.Fatal("no health report after heartbeat")
						}
						synctest.Wait()
						require.NotNil(t, report)
						require.True(t, report.Healthy, "%s", report.LastError)
						require.Len(t, report.ComponentHealthMap, tt.collectors)
						for _, health := range report.ComponentHealthMap {
							require.Len(t, health.ComponentHealthMap, tt.podsPerCollector)
						}

						if len(api.pods) > 0 {
							pod := api.pods[0]
							pool := report.ComponentHealthMap[pod.Namespace+"/"+api.collectors[0].Name]
							podHealth := pool.ComponentHealthMap[pod.Namespace+"/"+pod.Name]
							require.NotNil(t, podHealth)
							require.Equal(t, !updated, podHealth.Healthy)
							require.Equal(t, uint64(startTime.UnixNano()), podHealth.StartTimeUnixNano)
							if updated {
								require.Equal(t, string(corev1.PodFailed), podHealth.Status)
							}
						}

						requests := api.requestsSince(pos)
						if mode == "informer" {
							t.Logf("heartbeat %d: total=%d", beat, len(requests))
							require.Empty(t, requests)
							continue
						}
						var managed, reporting, pods, discovery int
						for _, req := range requests {
							switch {
							case req.path == probeCollectorsPath && strings.HasPrefix(req.selector, operator.ManagedLabelKey+" in "):
								managed++
							case req.path == probeCollectorsPath && req.selector == operator.ReportingLabelKey+"=true":
								reporting++
							case strings.HasSuffix(req.path, "/pods"):
								pods++
							case req.path == "/api" || req.path == "/apis" || req.path == "/api/v1" || req.path == "/apis/opentelemetry.io/v1beta1":
								discovery++
							default:
								t.Fatalf("unexpected heartbeat request: %+v", req)
							}
						}
						t.Logf("heartbeat %d: managed Collector LIST=%d, reporting Collector LIST=%d, Pod LIST=%d, discovery=%d, total=%d",
							beat, managed, reporting, pods, discovery, len(requests))
						require.Equal(t, 1, managed)
						require.Equal(t, 1, reporting)
						require.Equal(t, wantPodLists, pods)
						if beat == 1 {
							require.Positive(t, discovery)
						} else {
							require.Zero(t, discovery)
						}
					}
					if mode == "informer" {
						pos := len(api.requestsSince(0))
						_, err := applier.ListInstances()
						require.NoError(t, err)
						for _, req := range api.requestsSince(pos) {
							require.Equal(t, probeCollectorsPath, req.path)
							require.False(t, req.watch)
						}
						require.Len(t, api.requestsSince(pos), 2)
					}
				})
			})
		}
	}
}
