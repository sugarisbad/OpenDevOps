package source

import "strconv"

// These are Docker Official Image indexes, not architecture-specific manifests.
const (
	platformPostgresImage = "docker.io/library/postgres@sha256:97fb53376be3e4fb1a8a61421daa69dcc3bf2fa39bda3259f5245f9a455af1a9" // 17.12
	platformMySQLImage    = "docker.io/library/mysql@sha256:32e5836cf9530d670b55a27114f647c7d6bca27efacb87b47f83b41e7362c378"    // 8.4.13
	platformRedisImage    = "docker.io/library/redis@sha256:6958cfe3442d4b115602fcba225504639ce0044f8839dd7f0923220ce9acfc15"    // 8.2.13
)

func platformData(s PlatformSpec) []PlatformObject {
	container, port := platformDBContainer(s)
	if container == nil {
		return nil
	}
	name := s.Name + "-db"
	storage := strconv.Itoa(s.StorageGiB) + "Gi"
	if s.StorageGiB == 1024 {
		storage = "1Ti" // Kubernetes canonicalizes the maximum supported claim.
	}
	claim := PlatformObject{
		"accessModes": []string{"ReadWriteOnce"},
		"resources": PlatformObject{
			"requests": map[string]string{"storage": storage},
		},
	}
	if s.StorageClass != "" {
		claim["storageClassName"] = s.StorageClass
	}
	if s.RestoreFrom != "" {
		claim["dataSource"] = PlatformObject{
			"apiGroup": "snapshot.storage.k8s.io", "kind": "VolumeSnapshot", "name": s.RestoreFrom,
		}
	}
	selector := map[string]string{
		"app.kubernetes.io/part-of":   s.Name,
		"app.kubernetes.io/component": "database",
	}
	service := platformObject(s, "v1", "Service", name, PlatformObject{
		"type":     "ClusterIP",
		"selector": selector,
		"ports":    []PlatformObject{{"port": port, "targetPort": port, "protocol": "TCP"}},
	})
	volumes := []PlatformObject{{
		"name": "data", "persistentVolumeClaim": PlatformObject{"claimName": name},
	}}
	if s.Database == "postgres" {
		volumes = append(volumes, PlatformObject{"name": "initdb", "emptyDir": PlatformObject{}})
	}
	pod := PlatformObject{
		"automountServiceAccountToken": false,
		// All three pinned images create the database account with UID/GID 999.
		"securityContext": PlatformObject{
			"runAsNonRoot": true, "runAsUser": 999, "runAsGroup": 999,
			"fsGroup": 999, "fsGroupChangePolicy": "OnRootMismatch",
			"seccompProfile": PlatformObject{"type": "RuntimeDefault"},
		},
		"containers": []PlatformObject{container},
		"volumes":    volumes,
	}
	stateful := platformObject(s, "apps/v1", "StatefulSet", name, PlatformObject{
		"replicas":    1,
		"serviceName": name,
		"selector":    PlatformObject{"matchLabels": selector},
		"template":    PlatformObject{"metadata": PlatformObject{"labels": selector}, "spec": pod},
	})
	return []PlatformObject{platformObject(s, "v1", "PersistentVolumeClaim", name, claim), service, stateful}
}

// The quoted heredoc writes only fixed code. During first initialization the
// official entrypoint supplies PGPASSWORD for its socket-only temporary server.
// psql's \password reads both prompts from stdin and hashes the password locally.
const platformPostgresStart = `
: "${POSTGRES_PASSWORD:?}" "${APP_PASSWORD:?}"
case "$POSTGRES_PASSWORD$APP_PASSWORD" in
    *$'\n'*|*$'\r'*) echo >&2 'PostgreSQL passwords must be single-line'; exit 1 ;;
esac
if [[ "$APP_PASSWORD" == "$POSTGRES_PASSWORD" ]]; then
    echo >&2 'PostgreSQL app and admin passwords must differ'
    exit 1
fi
cat > /docker-entrypoint-initdb.d/10-app.sh <<'INIT'
#!/bin/sh
set -eu
psql -X -w -v ON_ERROR_STOP=1 -1 -U postgres -d app \
    -c 'CREATE ROLE app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS' \
    -c '\password app' \
    -c 'ALTER DATABASE app OWNER TO app' <<PASSWORD
$APP_PASSWORD
$APP_PASSWORD
PASSWORD
INIT
chmod 0700 /docker-entrypoint-initdb.d/10-app.sh
exec docker-entrypoint.sh postgres`

func platformDBContainer(s PlatformSpec) (PlatformObject, int) {
	secretEnv := func(name, key string) PlatformObject {
		return PlatformObject{
			"name": name,
			"valueFrom": PlatformObject{
				"secretKeyRef": PlatformObject{"name": s.DBSecret, "key": key},
			},
		}
	}
	var port int
	var mount string
	var probe []string
	container := PlatformObject{
		"name": s.Database,
		"resources": PlatformObject{
			"requests": map[string]string{"cpu": "250m", "memory": "512Mi"},
			"limits":   map[string]string{"cpu": "1", "memory": "1Gi"},
		},
		"securityContext": PlatformObject{
			"allowPrivilegeEscalation": false,
			"capabilities":             PlatformObject{"drop": []string{"ALL"}},
		},
	}
	// Initialize SQL databases below the volume root, which may contain lost+found.
	switch s.Database {
	case "postgres":
		port, mount = 5432, "/var/lib/postgresql/data"
		container["image"] = platformPostgresImage
		container["command"] = []string{"bash", "-ec", platformPostgresStart}
		container["env"] = []PlatformObject{
			{"name": "PGDATA", "value": mount + "/pgdata"},
			{"name": "POSTGRES_USER", "value": "postgres"},
			{"name": "POSTGRES_DB", "value": "app"},
			{"name": "POSTGRES_INITDB_ARGS", "value": "--auth-host=scram-sha-256 --auth-local=scram-sha-256"},
			secretEnv("POSTGRES_PASSWORD", "root-password"),
			secretEnv("APP_PASSWORD", "password"),
		}
		// A restored database may predate the separate, unprivileged app role.
		probe = []string{"sh", "-ec", `PGPASSWORD="$APP_PASSWORD" psql -X -w -h 127.0.0.1 -U app -d app -Atc \
    'SELECT NOT rolsuper FROM pg_roles WHERE rolname = current_user' | grep -qx t`}
	case "mysql":
		port, mount = 3306, "/var/lib/mysql"
		container["image"] = platformMySQLImage
		container["env"] = []PlatformObject{
			{"name": "MYSQL_USER", "value": "app"},
			{"name": "MYSQL_DATABASE", "value": "app"},
			{"name": "MYSQL_ROOT_HOST", "value": "localhost"},
			secretEnv("MYSQL_PASSWORD", "password"),
			secretEnv("MYSQL_ROOT_PASSWORD", "root-password"),
		}
		// The official entrypoint interpolates passwords into SQL and a client
		// option file. Reject unsafe delimiters before errors can echo either.
		container["command"] = []string{"bash", "-ec", `
: "${MYSQL_PASSWORD:?}" "${MYSQL_ROOT_PASSWORD:?}"
if [[ "$MYSQL_PASSWORD" == "$MYSQL_ROOT_PASSWORD" ]]; then
    echo >&2 'MySQL app and admin passwords must differ'
    exit 1
fi
case "$MYSQL_PASSWORD$MYSQL_ROOT_PASSWORD" in
    *"'"*|*\\*|*$'\n'*|*$'\r'*) echo >&2 'Unsupported MySQL password delimiter'; exit 1 ;;
esac
case "$MYSQL_ROOT_PASSWORD" in
    *'"'*) echo >&2 'Unsupported MySQL root password delimiter'; exit 1 ;;
esac
exec docker-entrypoint.sh mysqld --datadir=/var/lib/mysql/data`}
		probe = []string{"sh", "-ec", `MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -h 127.0.0.1 -u app -D app -e 'SELECT 1'`}
	case "redis":
		port, mount = 6379, "/data"
		container["image"] = platformRedisImage
		container["env"] = []PlatformObject{secretEnv("REDISCLI_AUTH", "password")}
		// Only a fixed-format ACL hash reaches Redis, via stdin. A malformed
		// password cannot inject a directive or appear in config diagnostics.
		container["command"] = []string{"bash", "-ec", `
: "${REDISCLI_AUTH:?}"
read -r digest _ < <(printf '%s' "$REDISCLI_AUTH" | sha256sum)
unset REDISCLI_AUTH
exec docker-entrypoint.sh redis-server - <<EOF
user default reset on #${digest} ~* &* +@all
appendonly yes
EOF`}
		probe = []string{"redis-cli", "-e", "ping"}
	default:
		return nil, 0
	}
	container["ports"] = []PlatformObject{{"containerPort": port}}
	mounts := []PlatformObject{{"name": "data", "mountPath": mount}}
	if s.Database == "postgres" {
		mounts = append(mounts, PlatformObject{"name": "initdb", "mountPath": "/docker-entrypoint-initdb.d"})
	}
	container["volumeMounts"] = mounts
	container["readinessProbe"] = PlatformObject{
		"exec": PlatformObject{"command": probe}, "timeoutSeconds": 3, "periodSeconds": 5,
	}
	return container, port
}

func platformBackup(s PlatformSpec) []PlatformObject {
	if s.SnapshotClass == "" {
		return nil
	}
	return []PlatformObject{platformObject(s, "snapshot.storage.k8s.io/v1", "VolumeSnapshot", s.Name+"-backup", PlatformObject{
		"volumeSnapshotClassName": s.SnapshotClass,
		"source":                  PlatformObject{"persistentVolumeClaimName": s.Name + "-db"},
	})}
}
