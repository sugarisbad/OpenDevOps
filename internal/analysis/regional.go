package analysis

import (
	"encoding/json"
	"net"
	"net/url"
	"strings"
)

type RegionalCluster struct {
	ID, Status, Health string
	IP                 string `json:"kube_api_ip"`
	Master             struct {
		Endpoints struct{ ExternalV4Endpoint, InternalV4Endpoint, ExternalV6Endpoint string }
	}
}
type RegionalGroup struct {
	ID, ClusterID, Status string
	Parent                string `json:"cluster_id"`
}
type RegionalPage struct {
	NodeGroups    []RegionalGroup
	NextPageToken string
}
type RegionalPipeline struct {
	ID          json.Number
	SHA, Status string
}

// RegionalEvidence is input only. Never serialize it for display.
type RegionalEvidence struct {
	Cluster                                    RegionalCluster
	Groups                                     []RegionalGroup
	Pipelines                                  []RegionalPipeline
	Server                                     string
	Deployment                                 RegionalDeployment
	ReplicaSets                                struct{ Items []RegionalReplica }
	Pods                                       struct{ Items []RegionalPod }
	CloudError, GroupError, CIError, KubeError string `json:"-"`
}

type RegionalMetadata struct {
	UID, Name, Namespace string
	OwnerReferences      []struct {
		UID, Kind  string
		Controller bool
	}
}

func (m RegionalMetadata) Owner(kind string) string {
	for _, o := range m.OwnerReferences {
		if o.Kind == kind && o.Controller {
			return o.UID
		}
	}
	return ""
}

type RegionalDeployment struct {
	Metadata RegionalMetadata
	Spec     struct {
		Template struct {
			Spec struct {
				Containers []struct{ Name, Image string }
			}
		}
	}
}
type RegionalReplica struct{ Metadata RegionalMetadata }
type RegionalPod struct {
	Metadata RegionalMetadata
	Status   struct {
		ContainerStatuses []struct {
			Name, ImageID string
			Ready         bool
			State         struct{ Waiting struct{ Reason string } }
		}
	}
}

func (r RegionalEvidence) Matches(server string, yc bool) bool {
	u, e := url.Parse(server)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return false
	}
	if !yc {
		return u.Hostname() == r.Cluster.IP && net.ParseIP(r.Cluster.IP) != nil && (u.Port() == "" || u.Port() == "443" || u.Port() == "6443")
	}
	ep := r.Cluster.Master.Endpoints
	for _, v := range []string{ep.ExternalV4Endpoint, ep.InternalV4Endpoint, ep.ExternalV6Endpoint} {
		if strings.TrimRight(server, "/") == strings.TrimRight(v, "/") {
			return true
		}
	}
	return false
}
