package source

func platformApp(s PlatformSpec) []PlatformObject {
	selector := map[string]string{
		"app.kubernetes.io/part-of":   s.Name,
		"app.kubernetes.io/component": "app",
	}
	service := platformObject(s, "v1", "Service", s.Name, PlatformObject{
		"type":     "ClusterIP",
		"selector": selector,
		"ports":    []PlatformObject{{"port": s.Port, "targetPort": s.Port, "protocol": "TCP"}},
	})
	container := PlatformObject{
		"name":           s.Name,
		"image":          s.Image,
		"ports":          []PlatformObject{{"containerPort": s.Port}},
		"readinessProbe": PlatformObject{"tcpSocket": PlatformObject{"port": s.Port}},
		"securityContext": PlatformObject{
			"allowPrivilegeEscalation": false,
			"capabilities":             PlatformObject{"drop": []string{"ALL"}},
		},
		"resources": PlatformObject{
			"requests": map[string]string{"cpu": "100m", "memory": "128Mi"},
			"limits":   map[string]string{"cpu": "1", "memory": "512Mi"},
		},
	}
	if env := platformAppEnv(s); len(env) > 0 {
		container["env"] = env
	}
	pod := PlatformObject{
		"automountServiceAccountToken": false,
		"securityContext": PlatformObject{
			"runAsNonRoot":   true,
			"runAsUser":      10001,
			"runAsGroup":     10001,
			"seccompProfile": PlatformObject{"type": "RuntimeDefault"},
		},
		"containers": []PlatformObject{container},
	}
	if s.PullSecret != "" {
		pod["imagePullSecrets"] = []PlatformObject{{"name": s.PullSecret}}
	}
	deployment := platformObject(s, "apps/v1", "Deployment", s.Name, PlatformObject{
		"replicas": s.Replicas,
		"selector": PlatformObject{"matchLabels": selector},
		"template": PlatformObject{"metadata": PlatformObject{"labels": selector}, "spec": pod},
	})
	objects := []PlatformObject{service, deployment}
	if s.Host != "" {
		objects = append(objects, platformAppIngress(s))
	}
	if s.MaxReplicas > 0 {
		objects = append(objects, platformObject(s, "autoscaling/v2", "HorizontalPodAutoscaler", s.Name, PlatformObject{
			"scaleTargetRef": PlatformObject{"apiVersion": "apps/v1", "kind": "Deployment", "name": s.Name},
			"minReplicas":    s.Replicas,
			"maxReplicas":    s.MaxReplicas,
			"metrics": []PlatformObject{{
				"type": "Resource",
				"resource": PlatformObject{
					"name":   "cpu",
					"target": PlatformObject{"type": "Utilization", "averageUtilization": 70},
				},
			}},
		}))
	}
	return objects
}

func platformAppEnv(s PlatformSpec) []PlatformObject {
	secretEnv := func(name, secret, key string) PlatformObject {
		return PlatformObject{
			"name": name,
			"valueFrom": PlatformObject{
				"secretKeyRef": PlatformObject{"name": secret, "key": key},
			},
		}
	}
	var env []PlatformObject
	if s.ObjectSecret != "" {
		env = append(env,
			secretEnv("S3_ENDPOINT", s.ObjectSecret, "endpoint"),
			secretEnv("S3_BUCKET", s.ObjectSecret, "bucket"),
			secretEnv("AWS_ACCESS_KEY_ID", s.ObjectSecret, "access-key"),
			secretEnv("AWS_SECRET_ACCESS_KEY", s.ObjectSecret, "secret-key"),
		)
	}
	port, user, database := "", "app", "app"
	switch s.Database {
	case "postgres":
		port = "5432"
	case "mysql":
		port = "3306"
	case "redis":
		port, user, database = "6379", "default", "0"
	default:
		return env
	}
	return append(env,
		PlatformObject{"name": "DB_HOST", "value": s.Name + "-db"},
		PlatformObject{"name": "DB_PORT", "value": port},
		PlatformObject{"name": "DB_USER", "value": user},
		PlatformObject{"name": "DB_NAME", "value": database},
		secretEnv("DB_PASSWORD", s.DBSecret, "password"),
	)
}

func platformAppIngress(s PlatformSpec) PlatformObject {
	path := PlatformObject{
		"path":     "/",
		"pathType": "Prefix",
		"backend": PlatformObject{"service": PlatformObject{
			"name": s.Name,
			"port": PlatformObject{"number": s.Port},
		}},
	}
	spec := PlatformObject{
		"ingressClassName": s.IngressClass,
		"rules": []PlatformObject{{
			"host": s.Host,
			"http": PlatformObject{"paths": []PlatformObject{path}},
		}},
	}
	if s.TLSSecret != "" {
		spec["tls"] = []PlatformObject{{"hosts": []string{s.Host}, "secretName": s.TLSSecret}}
	}
	ingress := platformObject(s, "networking.k8s.io/v1", "Ingress", s.Name, spec)
	if s.ExternalDNS {
		ingress["metadata"].(PlatformObject)["annotations"] = map[string]string{
			"external-dns.alpha.kubernetes.io/hostname": s.Host,
		}
	}
	return ingress
}
