# Create a Peat database for a Go app

This guide uses an app named `example-app` on alrest. Its Deployment and Peat Database share the `example-app` namespace.

## Create the database

Make sure that the `peat` Platform reports `Ready`.

```sh
kubectl --context admin@alrest get platform peat
```

Save the following resource as `database.yaml` beside the app's Deployment manifest. Replace the example name and namespace with those of your app. Each Database name must be unique across the Peat Platform.

```yaml
apiVersion: peat.zabaca.com/v1alpha1
kind: Database
metadata:
  name: example-app
  namespace: example-app
spec:
  pgVersion: 18
```

If the app uses Kustomize, add `database.yaml` to its `resources` list. Apply the Database after its namespace exists.

```sh
kubectl --context admin@alrest apply -f database.yaml
kubectl --context admin@alrest -n example-app wait \
  --for=jsonpath='{.status.phase}'=Ready database/example-app --timeout=2m
kubectl --context admin@alrest -n example-app get \
  secret/example-app-login configmap/peat-ca -o name
```

Peat creates the `example-app-login` Secret and the `peat-ca` ConfigMap in the app's namespace. The Secret's `url` key includes the credentials, the gateway hostname, the SQL database name, and `sslmode=verify-full`. Use that URL as supplied. The SQL database name in the URL is `app`.

## Connect the Deployment

Merge this fragment into the app's Deployment. Use the existing container name in place of `example-app` if it differs.

```yaml
spec:
  template:
    spec:
      containers:
        - name: example-app
          env:
            - name: DATABASE_URL
              valueFrom:
                secretKeyRef:
                  name: example-app-login
                  key: url
            - name: PGSSLROOTCERT
              value: /etc/peat/ca.crt
            - name: PGCONNECT_TIMEOUT
              value: "30"
          volumeMounts:
            - name: peat-ca
              mountPath: /etc/peat
              readOnly: true
      volumes:
        - name: peat-ca
          configMap:
            name: peat-ca
            items:
              - key: ca.crt
                path: ca.crt
```

The PostgreSQL driver uses the CA file to check the server certificate. Preserve the hostname from the URL for TLS and Peat's gateway routing. Treat the URL as a secret.

## Connect an App resource

If you use an `x.within.website/v1` App, merge these entries into its `spec`. Keep the App and Database in the same namespace.

```yaml
spec:
  env:
    - name: DATABASE_URL
      valueFrom:
        secretKeyRef:
          name: example-app-login
          key: url
    - name: PGSSLROOTCERT
      value: /etc/peat/ca.crt
    - name: PGCONNECT_TIMEOUT
      value: "30"
  configMapMounts:
    - name: peat-ca
      mountPath: /etc/peat
```

Use the same GORM code for both resource types. If the Peat login changes, restart the app pods so they load the new environment variable.

## Open the database with GORM

Add the PostgreSQL driver from the app's Go module.

```sh
go get gorm.io/driver/postgres
```

Call `openDatabase` once at app startup. Pass the resulting `*gorm.DB` to the code that needs it.

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func openDatabase(ctx context.Context) (*gorm.DB, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		DisableAutomaticPing: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL database: %w", err)
	}

	pool, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get PostgreSQL connection pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if err := pool.PingContext(pingCtx); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}

	return db, nil
}
```

Close the underlying `sql.DB` at app shutdown. Keep the app's schema migrations in its normal migration step.

## Check startup

Peat can report a Database as `Ready` while its compute sleeps. The first connection starts a compute pod. Open connections in the pool keep the database awake.

If the first connection fails, check the Database status and the Peat compute pods.

```sh
kubectl --context admin@alrest -n example-app get database example-app -o wide
kubectl --context admin@alrest -n peat-compute get pods
kubectl --context admin@alrest -n peat-gateway logs deploy/peat-gateway --tail=30
```

If the gateway reports `Too many pods`, check the available pod slots on the Peat node. If TLS fails, check the CA mount and the hostname in the app's connection configuration.

## References

- [Peat database creation and connections](https://github.com/Zabaca/peat/blob/release-2026-11-29.1/guide/install.md#6-make-a-database)
- [GORM PostgreSQL driver](https://gorm.io/docs/connecting_to_the_database.html#PostgreSQL)
