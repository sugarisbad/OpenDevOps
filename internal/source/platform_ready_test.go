package source

import (
	"strings"
	"testing"
)

func TestPlatformReadyRollout(t *testing.T) {
	const deployment = `{
		"metadata":{"generation":4},"spec":{"replicas":5},
		"status":{"observedGeneration":4,"replicas":5,"readyReplicas":5,
			"updatedReplicas":5,"availableReplicas":5}
	}`
	const stateful = `{
		"metadata":{"generation":2},"spec":{"replicas":1},
		"status":{"observedGeneration":2,"replicas":1,"readyReplicas":1,
			"updatedReplicas":1,"currentRevision":"v2","updateRevision":"v2"}
	}`
	for _, tc := range []struct {
		name, kind, raw string
		ready           bool
	}{
		{"live scaled deployment", "Deployment", deployment, true},
		{"stale", "Deployment", strings.Replace(deployment, `"observedGeneration":4`, `"observedGeneration":3`, 1), false},
		{"surge", "Deployment", strings.Replace(deployment, `"replicas":5,"readyReplicas"`, `"replicas":6,"readyReplicas"`, 1), false},
		{"old pods", "Deployment", strings.Replace(deployment, `"updatedReplicas":5`, `"updatedReplicas":4`, 1), false},
		{"not ready", "Deployment", strings.Replace(deployment, `"readyReplicas":5`, `"readyReplicas":4`, 1), false},
		{"not available", "Deployment", strings.Replace(deployment, `"availableReplicas":5`, `"availableReplicas":4`, 1), false},
		{"zero pods", "Deployment", `{"metadata":{"generation":1},"spec":{"replicas":0},"status":{"observedGeneration":1}}`, false},
		{"stateful rollout", "StatefulSet", stateful, true},
		{"not observed", "StatefulSet", strings.Replace(stateful, `"observedGeneration":2,`, "", 1), false},
		{"old revision", "StatefulSet", strings.Replace(stateful, `"v2"`, `"v1"`, 1), false},
		{"no revisions", "StatefulSet", strings.ReplaceAll(stateful, `"v2"`, `""`), false},
		{"previous timeout", "Deployment", `{"metadata":{"generation":3},"status":{"observedGeneration":2,
			"conditions":[{"type":"Progressing","status":"False","reason":"ProgressDeadlineExceeded"}]}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ready, err := platformReady(tc.kind, []byte(tc.raw))
			if err != nil || ready != tc.ready {
				t.Fatalf("got (%t, %v), want (%t, nil)", ready, err, tc.ready)
			}
		})
	}
}

func TestPlatformReadyResources(t *testing.T) {
	const hpa = "HorizontalPodAutoscaler"
	const conditions = `[{"type":"ScalingActive","status":"True"},{"type":"AbleToScale","status":"True"}]`
	for _, tc := range []struct {
		name, kind, raw string
		ready           bool
	}{
		{"bound", "PersistentVolumeClaim", `{"status":{"phase":"Bound"}}`, true},
		{"pending", "PersistentVolumeClaim", `{"status":{"phase":"Pending"}}`, false},
		{"snapshot", "VolumeSnapshot", `{"status":{"readyToUse":true,"boundVolumeSnapshotContentName":"content","error":null}}`, true},
		{"unbound", "VolumeSnapshot", `{"status":{"readyToUse":true}}`, false},
		{"creating", "VolumeSnapshot", `{"status":{"boundVolumeSnapshotContentName":"content"}}`, false},
		{"cluster IP", "Service", `{"spec":{"clusterIP":"10.96.0.5"}}`, true},
		{"IPv6", "Service", `{"spec":{"clusterIP":"fd00::7"}}`, true},
		{"headless", "Service", `{"spec":{"clusterIP":"None"}}`, false},
		{"unassigned", "Service", `{"spec":{}}`, false},
		{"ingress IP", "Ingress", `{"status":{"loadBalancer":{"ingress":[{"ip":"192.0.2.3"}]}}}`, true},
		{"ingress hostname", "Ingress", `{"status":{"loadBalancer":{"ingress":[{},{"hostname":"lb.example.org"}]}}}`, true},
		{"no address", "Ingress", `{"status":{"loadBalancer":{"ingress":[{}]}}}`, false},
		{"active", hpa, `{"metadata":{"generation":2},"status":{"observedGeneration":2,"conditions":` + conditions + `}}`, true},
		{"optional generation", hpa, `{"status":{"conditions":` + conditions + `}}`, true},
		{"old metrics", hpa, `{"metadata":{"generation":2},"status":{"observedGeneration":1,"conditions":` + conditions + `}}`, false},
		{"missing condition", hpa, `{"status":{"conditions":[{"type":"ScalingActive","status":"True"}]}}`, false},
		{"metrics pending", hpa, `{"status":{"conditions":[{"type":"AbleToScale","status":"True"},{"type":"ScalingActive","status":"False"}]}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ready, err := platformReady(tc.kind, []byte(tc.raw))
			if err != nil || ready != tc.ready {
				t.Fatalf("got (%t, %v), want (%t, nil)", ready, err, tc.ready)
			}
		})
	}
}

func TestPlatformReadyFailures(t *testing.T) {
	for _, tc := range []struct{ name, kind, raw string }{
		{"invalid JSON", "Service", `{"private-data":`},
		{"null", "Service", " null\n"},
		{"unknown kind", "private-data", `{}`},
		{"deleting", "Service", `{"metadata":{"deletionTimestamp":"private-data"},"spec":{"clusterIP":"10.96.0.5"}}`},
		{"lost", "PersistentVolumeClaim", `{"status":{"phase":"Lost","message":"private-data"}}`},
		{"snapshot error", "VolumeSnapshot", `{"status":{"readyToUse":true,"boundVolumeSnapshotContentName":"content","error":{"message":"private-data"}}}`},
		{"deadline", "Deployment", `{"metadata":{"generation":1},"status":{"observedGeneration":1,
			"conditions":[{"type":"Progressing","status":"False","reason":"ProgressDeadlineExceeded","message":"private-data"}]}}`},
		{"replica failure", "Deployment", `{"metadata":{"generation":1},"status":{"observedGeneration":1,
			"conditions":[{"type":"ReplicaFailure","status":"True","reason":"private-data"}]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ready, err := platformReady(tc.kind, []byte(tc.raw))
			if ready || err == nil || strings.Contains(err.Error(), "private-data") {
				t.Fatal("expected a terminal failure without resource data")
			}
		})
	}
}
