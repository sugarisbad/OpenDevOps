package source

import (
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
)

// platformReady checks one identity-verified resource. A false result with no
// error means the controller may still be reconciling it.
func platformReady(kind string, raw []byte) (bool, error) {
	var obj *struct {
		Metadata struct {
			Generation        int64
			DeletionTimestamp string
		}
		Spec struct {
			Replicas  int
			ClusterIP string
		}
		Status struct {
			ObservedGeneration                 *int64
			Replicas, ReadyReplicas            int
			UpdatedReplicas, AvailableReplicas int
			UnavailableReplicas                int
			CurrentRevision, UpdateRevision    string
			Conditions                         []struct{ Type, Status, Reason string }
			Phase                              string
			ReadyToUse                         bool
			BoundVolumeSnapshotContentName     string
			Error                              *struct{}
			LoadBalancer                       struct {
				Ingress []struct{ IP, Hostname string }
			}
		}
	}
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return false, errors.New("invalid platform resource response")
	}
	if obj.Metadata.DeletionTimestamp != "" {
		return false, errors.New("platform resource is being deleted")
	}
	s := obj.Status
	generation := obj.Metadata.Generation
	observed := s.ObservedGeneration != nil && generation > 0 && *s.ObservedGeneration == generation
	switch kind {
	case "Deployment", "StatefulSet":
		if !observed {
			return false, nil
		}
		// The HPA can change the desired count after the manifest is applied.
		want := obj.Spec.Replicas
		ready := want > 0 && s.Replicas == want && s.UpdatedReplicas == want && s.ReadyReplicas == want
		if kind == "StatefulSet" {
			return ready && s.CurrentRevision != "" && s.CurrentRevision == s.UpdateRevision, nil
		}
		for _, c := range s.Conditions {
			if c.Type == "Progressing" && c.Status == "False" && c.Reason == "ProgressDeadlineExceeded" {
				return false, errors.New("deployment exceeded its progress deadline")
			}
			if c.Type == "ReplicaFailure" && c.Status == "True" {
				return false, errors.New("deployment reported a replica failure")
			}
		}
		return ready && s.AvailableReplicas == want && s.UnavailableReplicas == 0, nil
	case "PersistentVolumeClaim":
		if s.Phase == "Lost" {
			return false, errors.New("persistent volume claim lost its volume")
		}
		return s.Phase == "Bound", nil
	case "VolumeSnapshot":
		if s.Error != nil {
			return false, errors.New("volume snapshot reported an error")
		}
		return s.ReadyToUse && strings.TrimSpace(s.BoundVolumeSnapshotContentName) != "", nil
	case "Service":
		_, err := netip.ParseAddr(obj.Spec.ClusterIP)
		return err == nil, nil
	case "Ingress":
		for _, addr := range s.LoadBalancer.Ingress {
			if _, err := netip.ParseAddr(addr.IP); err == nil || strings.TrimSpace(addr.Hostname) != "" {
				return true, nil
			}
		}
		return false, nil
	case "HorizontalPodAutoscaler":
		// Some HPA controllers do not populate status.observedGeneration.
		if s.ObservedGeneration != nil && !observed {
			return false, nil
		}
		var able, active bool
		for _, c := range s.Conditions {
			switch c.Type {
			case "AbleToScale":
				able = c.Status == "True"
			case "ScalingActive":
				active = c.Status == "True"
			}
		}
		return able && active, nil
	default:
		return false, errors.New("unsupported platform resource kind")
	}
}
