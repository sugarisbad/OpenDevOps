package source

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPlatformData(t *testing.T) {
	if platformData(PlatformSpec{}) != nil {
		t.Fatal("an application without a database should not create storage or a DB workload")
	}
	for _, tc := range []struct {
		engine, mount, passwordEnv, client string
		port                               int
	}{
		{"postgres", "/var/lib/postgresql/data", "APP_PASSWORD", "psql", 5432},
		{"mysql", "/var/lib/mysql", "MYSQL_PASSWORD", "mysql", 3306},
		{"redis", "/data", "REDISCLI_AUTH", "redis-cli", 6379},
	} {
		t.Run(tc.engine, func(t *testing.T) {
			s := PlatformSpec{
				Namespace: "demo", Name: "shop", Database: tc.engine, DBSecret: "db-credentials",
				StorageGiB: 27, Replicas: 3, Port: 8080,
			}
			objects := platformData(s)
			if len(objects) != 3 {
				t.Fatalf("got %d objects, want a claim, service and StatefulSet", len(objects))
			}
			for i, kind := range []string{"PersistentVolumeClaim", "Service", "StatefulSet"} {
				obj := objects[i]
				meta := obj["metadata"].(PlatformObject)
				if obj["kind"] != kind || meta["namespace"] != s.Namespace || meta["name"] != "shop-db" {
					t.Fatalf("incorrect %s identity: %v", kind, meta)
				}
			}
			claim := objects[0]["spec"].(PlatformObject)
			requests := claim["resources"].(PlatformObject)["requests"].(map[string]string)
			if requests["storage"] != "27Gi" || !slices.Equal(claim["accessModes"].([]string), []string{"ReadWriteOnce"}) ||
				claim["storageClassName"] != nil || claim["dataSource"] != nil {
				t.Fatalf("unexpected default claim: %v", claim)
			}
			service, stateful := objects[1]["spec"].(PlatformObject), objects[2]["spec"].(PlatformObject)
			template := stateful["template"].(PlatformObject)
			labels := template["metadata"].(PlatformObject)["labels"].(map[string]string)
			if stateful["replicas"] != 1 || stateful["serviceName"] != "shop-db" ||
				labels["app.kubernetes.io/part-of"] != s.Name || labels["app.kubernetes.io/component"] != "database" ||
				!maps.Equal(labels, service["selector"].(map[string]string)) ||
				!maps.Equal(labels, stateful["selector"].(PlatformObject)["matchLabels"].(map[string]string)) {
				t.Fatal("the service and StatefulSet must target just this application's database pod")
			}
			pod := template["spec"].(PlatformObject)
			container := pod["containers"].([]PlatformObject)[0]
			mount := container["volumeMounts"].([]PlatformObject)[0]
			volume := pod["volumes"].([]PlatformObject)[0]
			if volume["persistentVolumeClaim"].(PlatformObject)["claimName"] != "shop-db" ||
				mount["name"] != volume["name"] || mount["mountPath"] != tc.mount {
				t.Fatal("database must store its data on the dedicated claim")
			}
			port := service["ports"].([]PlatformObject)[0]
			if service["type"] != "ClusterIP" || port["port"] != tc.port || port["targetPort"] != tc.port ||
				container["ports"].([]PlatformObject)[0]["containerPort"] != tc.port {
				t.Fatal("expected an internal service forwarding to the database port")
			}
			image := regexp.MustCompile(`^docker\.io/library/` + tc.engine + `@sha256:[0-9a-f]{64}$`)
			if !image.MatchString(container["image"].(string)) {
				t.Fatal("expected a digest-pinned official database image")
			}
			resources := container["resources"].(PlatformObject)
			if !maps.Equal(resources["requests"].(map[string]string), map[string]string{"cpu": "250m", "memory": "512Mi"}) ||
				!maps.Equal(resources["limits"].(map[string]string), map[string]string{"cpu": "1", "memory": "1Gi"}) {
				t.Fatal("expected canonical CPU and memory requests and limits")
			}
			probe := container["readinessProbe"].(PlatformObject)["exec"].(PlatformObject)["command"].([]string)
			check := strings.Join(probe, " ")
			cmd := strings.Join(container["command"].([]string), " ")
			if strings.Contains(cmd+check, "$(") {
				t.Fatal("shell expressions must not trigger Kubernetes variable expansion")
			}
			if !strings.Contains(check, tc.client) || strings.Contains(check, "--password") ||
				strings.Contains(check, " -a ") || strings.Contains(check, "ROOT_PASSWORD") {
				t.Fatal("expected a readiness query without root access or a password argument")
			}
			values, refs := map[string]string{}, map[string]string{}
			for _, entry := range container["env"].([]PlatformObject) {
				name := entry["name"].(string)
				if from, ok := entry["valueFrom"].(PlatformObject); ok {
					ref := from["secretKeyRef"].(PlatformObject)
					if ref["name"] != s.DBSecret || entry["value"] != nil {
						t.Fatalf("invalid secret source for %s", name)
					}
					refs[name] = ref["key"].(string)
				} else {
					values[name] = entry["value"].(string)
				}
			}
			want := map[string]string{tc.passwordEnv: "password"}
			switch tc.engine {
			case "mysql":
				want["MYSQL_ROOT_PASSWORD"] = "root-password"
				if values["MYSQL_USER"] != "app" || values["MYSQL_DATABASE"] != "app" || values["MYSQL_ROOT_HOST"] != "localhost" {
					t.Fatal("expected app credentials and a local-only root account")
				}
			case "postgres":
				want["POSTGRES_PASSWORD"] = "root-password"
				if values["POSTGRES_USER"] != "postgres" || values["POSTGRES_DB"] != "app" ||
					!strings.Contains(values["POSTGRES_INITDB_ARGS"], "--auth-host=scram-sha-256") ||
					!strings.HasPrefix(values["PGDATA"], tc.mount+"/") {
					t.Fatal("expected a separate PostgreSQL administrator and authenticated TCP connections")
				}
				if !strings.Contains(check, `PGPASSWORD="$APP_PASSWORD"`) || strings.Contains(check, "POSTGRES_PASSWORD") ||
					!strings.Contains(check, "-h 127.0.0.1 -U app -d app") || !strings.Contains(check, "NOT rolsuper") {
					t.Fatal("readiness must use the app credentials and reject a restored superuser")
				}
			case "redis":
				if !strings.Contains(cmd, "sha256sum") || !strings.Contains(cmd, "user default reset on #") ||
					strings.Contains(cmd, "requirepass") || !strings.Contains(cmd, "appendonly yes") {
					t.Fatal("expected hashed ACL authentication and append-only persistence")
				}
			}
			if !maps.Equal(refs, want) {
				t.Fatalf("wrong secret references: %v", refs)
			}
		})
	}
}

func TestPlatformDataPostgresInit(t *testing.T) {
	s := PlatformSpec{Namespace: "demo", Name: "shop", Database: "postgres", DBSecret: "shop-passwords", StorageGiB: 1024}
	objects := platformData(s)
	claim := objects[0]["spec"].(PlatformObject)
	if claim["resources"].(PlatformObject)["requests"].(map[string]string)["storage"] != "1Ti" {
		t.Fatal("the maximum claim must use the same quantity spelling as the API server")
	}
	pod := objects[2]["spec"].(PlatformObject)["template"].(PlatformObject)["spec"].(PlatformObject)
	container := pod["containers"].([]PlatformObject)[0]
	security := pod["securityContext"].(PlatformObject)
	volumes := pod["volumes"].([]PlatformObject)
	mounts := container["volumeMounts"].([]PlatformObject)
	if len(volumes) != 2 || len(mounts) != 2 || volumes[1]["emptyDir"] == nil ||
		volumes[1]["name"] != mounts[1]["name"] || mounts[1]["mountPath"] != "/docker-entrypoint-initdb.d" ||
		mounts[1]["readOnly"] == true || security["fsGroup"] != 999 || security["runAsGroup"] != 999 {
		t.Fatal("the non-root PostgreSQL wrapper needs a writable, ephemeral init directory")
	}
	command := container["command"].([]string)
	_, after, ok := strings.Cut(command[2], "/docker-entrypoint-initdb.d/10-app.sh <<'INIT'\n")
	init, tail, closed := strings.Cut(after, "\nINIT\n")
	if !ok || !closed || !strings.HasSuffix(tail, "exec docker-entrypoint.sh postgres") ||
		!strings.Contains(init, "ON_ERROR_STOP=1") || !strings.Contains(init, "CREATE ROLE app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE") ||
		!strings.Contains(init, "ALTER DATABASE app OWNER TO app") {
		t.Fatal("first boot must create a non-admin app role and transfer database ownership")
	}
	sql, stdin, ok := strings.Cut(init, "<<PASSWORD\n")
	if !ok || !strings.Contains(sql, `-c '\password app'`) || strings.Contains(sql, "$") ||
		stdin != "$APP_PASSWORD\n$APP_PASSWORD\nPASSWORD" {
		t.Fatal("only psql's two password prompts may receive the app password")
	}
}

func TestPlatformDataSnapshots(t *testing.T) {
	s := PlatformSpec{Namespace: "demo", Name: "shop", Database: "postgres", StorageGiB: 10, StorageClass: "fast", RestoreFrom: "old-backup"}
	if platformBackup(s) != nil {
		t.Fatal("restoring a snapshot must not automatically request another backup")
	}
	claim := platformData(s)[0]["spec"].(PlatformObject)
	src := claim["dataSource"].(PlatformObject)
	if claim["storageClassName"] != "fast" || src["apiGroup"] != "snapshot.storage.k8s.io" ||
		src["kind"] != "VolumeSnapshot" || src["name"] != "old-backup" || src["namespace"] != nil {
		t.Fatalf("expected a same-namespace snapshot restore: %v", claim)
	}
	s.SnapshotClass = "csi-backup"
	objects := platformBackup(s)
	if len(objects) != 1 || objects[0]["kind"] != "VolumeSnapshot" || objects[0]["apiVersion"] != "snapshot.storage.k8s.io/v1" {
		t.Fatalf("expected a single v1 snapshot: %v", objects)
	}
	meta, spec := objects[0]["metadata"].(PlatformObject), objects[0]["spec"].(PlatformObject)
	if meta["namespace"] != s.Namespace || meta["name"] != "shop-backup" || spec["volumeSnapshotClassName"] != s.SnapshotClass ||
		spec["source"].(PlatformObject)["persistentVolumeClaimName"] != "shop-db" {
		t.Fatalf("expected a snapshot of the new claim: %v", objects)
	}
}
