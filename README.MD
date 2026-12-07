[![Go build](https://github.com/Netcracker/qubership-core-lib-go-paas-mediation-client/actions/workflows/go-build.yml/badge.svg)](https://github.com/Netcracker/qubership-core-lib-go-paas-mediation-client/actions/workflows/go-build.yml)
[![Coverage](https://sonarcloud.io/api/project_badges/measure?metric=coverage&project=Netcracker_qubership-core-lib-go-paas-mediation-client)](https://sonarcloud.io/summary/overall?id=Netcracker_qubership-core-lib-go-paas-mediation-client)
[![duplicated_lines_density](https://sonarcloud.io/api/project_badges/measure?metric=duplicated_lines_density&project=Netcracker_qubership-core-lib-go-paas-mediation-client)](https://sonarcloud.io/summary/overall?id=Netcracker_qubership-core-lib-go-paas-mediation-client)
[![vulnerabilities](https://sonarcloud.io/api/project_badges/measure?metric=vulnerabilities&project=Netcracker_qubership-core-lib-go-paas-mediation-client)](https://sonarcloud.io/summary/overall?id=Netcracker_qubership-core-lib-go-paas-mediation-client)
[![bugs](https://sonarcloud.io/api/project_badges/measure?metric=bugs&project=Netcracker_qubership-core-lib-go-paas-mediation-client)](https://sonarcloud.io/summary/overall?id=Netcracker_qubership-core-lib-go-paas-mediation-client)
[![code_smells](https://sonarcloud.io/api/project_badges/measure?metric=code_smells&project=Netcracker_qubership-core-lib-go-paas-mediation-client)](https://sonarcloud.io/summary/overall?id=Netcracker_qubership-core-lib-go-paas-mediation-client)

Golang implementation of paas agnostic access to the resources of Openshift/Kubernetes

---

> ## IMPORTANT: Route read operations in dual mode (`GATEWAY_SYSTEM_TYPE`)
>
> When `GATEWAY_SYSTEM_TYPE` contains `gateway-api-default` — **including dual mode**
> (`legacy-ingress,gateway-api-default` or `gateway-api-default,legacy-ingress`) —
> the following **read** operations behave exactly as if only Gateway API (HTTPRoute) mode were enabled:
>
> | Operation | Read source |
> |-----------|-------------|
> | `GetRoute` | `HTTPRoute` only (not Ingress) |
> | `GetRouteList` | `HTTPRoute` only (not Ingress) |
> | `WatchRoutes` | `HTTPRoute` watch only (not Ingress) |
> | `GetBadRouteLists` | empty list (Ingress bad-route tracking is not used in this mode) |
>
> The response format is unchanged: clients still receive `entity.Route`.
>
> **Write operations are not affected by this rule.** In dual mode, `CreateRoute`, `UpdateRoute`, and
> `DeleteRoute` still operate on **both** HTTPRoute and Ingress when both values are present in
> `GATEWAY_SYSTEM_TYPE`.
>
> Configure `GATEWAY_SYSTEM_TYPE` via the `gateway.system.type` property when building the client.

---

> ## Gateway API HTTPRoute Timeouts
>
> When `GATEWAY_SYSTEM_TYPE` contains `gateway-api-default`, the library automatically creates 
> [Envoy Gateway BackendTrafficPolicy](https://gateway.envoyproxy.io/docs/api/extension_types/#backendtrafficpolicy) 
> resources alongside HTTPRoutes to configure idle timeouts and GRPC backend protocol.
>
> **Timeout priority (highest first):**
> 1. `spec.streamIdleTimeout` (`Route.Spec.StreamIdleTimeout`) — explicit per-route Gateway API duration (`"1800s"`, `"30m"`, `"1h30m"`)
> 2. `HTTP_ROUTE_REQUEST_IDLE_TIMEOUT` / property `http.route.request.idle.timeout` (service/platform default)
> 3. Legacy nginx annotations: `max(proxy-read-timeout, proxy-send-timeout)` (values in seconds, converted to `streamIdleTimeout`)
>
> `streamIdleTimeout` is a **spec field**, not an annotation. A metadata annotation named `streamIdleTimeout` is copied onto the HTTPRoute and **ignored** by this library and by Envoy Gateway. `HTTP_ROUTE_REQUEST_IDLE_TIMEOUT` is a service-level property, not a per-request annotation.
>
> **REST body (paas-mediation create/update route) — correct:**
> ```json
> {
>   "metadata": {
>     "name": "example",
>     "annotations": {
>       "argocd.argoproj.io/tracking-id": "..."
>     }
>   },
>   "spec": {
>     "host": "example.com",
>     "pathType": "Prefix",
>     "path": "/",
>     "to": { "name": "example" },
>     "port": { "targetPort": 8080 },
>     "streamIdleTimeout": "668s"
>   }
> }
> ```
> Result: BackendTrafficPolicy with `spec.timeout.http.streamIdleTimeout: 668s`. Nginx timeout annotations may be present; they are ignored when `spec.streamIdleTimeout` is set.
>
> **Wrong — timeout in annotations (BTP is not created from this):**
> ```json
> {
>   "metadata": {
>     "name": "example",
>     "annotations": {
>       "streamIdleTimeout": "668s"
>     }
>   },
>   "spec": {
>     "host": "example.com",
>     "path": "/",
>     "to": { "name": "example" },
>     "port": { "targetPort": 8080 }
>   }
> }
> ```
> Result: HTTPRoute is created; `streamIdleTimeout` stays as a useless annotation. No BackendTrafficPolicy unless a platform default or nginx `proxy-read-timeout` / `proxy-send-timeout` is set.
>
> **When BackendTrafficPolicy is created:** if a timeout is resolved from the priority list above, or the route has `nginx.ingress.kubernetes.io/backend-protocol: GRPC`. If none of these apply, HTTPRoute is still created and BTP is skipped.
>
> **Go usage example:**
> ```go
> route := &entity.Route{
>     Spec: entity.RouteSpec{
>         Host: "example.com",
>         StreamIdleTimeout: "1800s",  // spec field — takes precedence over nginx annotations
>         // For filters (headers, redirects, CORS), use Filters field:
>         // Filters: []gatewayv1.HTTPRouteFilter{...},
>     },
> }
> client.CreateRoute(ctx, route, namespace)
> ```
>
> **RBAC (required on the service that uses this library):** create/update/delete of HTTPRoute also create/update/delete
> a companion `BackendTrafficPolicy`. The service ServiceAccount must be allowed to manage
> `gateway.envoyproxy.io` `backendtrafficpolicies` (same verbs as for HTTPRoute writes):
>
> ```yaml
> - apiGroups:
>     - gateway.envoyproxy.io
>   verbs:
>     - get
>     - list
>     - watch
>     - create
>     - update
>     - patch
>     - delete
>   resources:
>     - backendtrafficpolicies
> ```
>
> Without these permissions HTTPRoute may still be created, but BackendTrafficPolicy apply is skipped or fails.
>
> **Notes:**
> - Duration must include a unit (`s`, `m`, `h`, `ms`). `"668"` without a suffix is invalid.
> - `proxy-connect-timeout` is ignored (gateway defaults are sufficient)
> - Do NOT use HTTPRoute `spec.timeouts.request` (kills streaming requests)
> - BackendTrafficPolicy is Envoy Gateway alpha API (v1alpha1)
> - Requires Envoy Gateway v1.8.0+. Older versions may not support `useClientProtocol` / `mergeType: StrategicMerge` on `BackendTrafficPolicy`.
> - See the platform Gateway API Migration guide (section on custom timeouts) for full details.

---

<!-- TOC -->
      * [Supported operations:](#supported-operations)
      * [Usage:](#usage)
      * [Create client with all type of caches enabled](#create-client-with-all-type-of-caches-enabled)
      * [Create client with cache for Service and ConfigMap only](#create-client-with-cache-for-service-and-configmap-only)
      * [Create client with custom rollout executor](#create-client-with-custom-rollout-executor)
        * [Custom rollout parallelism level](#custom-rollout-parallelism-level)
        * [Run rollout in parallel](#run-rollout-in-parallel)
        * [Run rollout sequentially](#run-rollout-sequentially)
      * [Blue Green detection mechanism for Ingress creation](#blue-green-detection-mechanism-for-ingress-creation)
<!-- TOC -->

#### Supported operations:
* CRUD operations on resources
* Watch API on resources changes

#### Usage:

 Requirements:
 1. Register security implementation - dummy or your own, the following example shows registration of required services:
    ```go
    import (
        "github.com/netcracker/qubership-core-lib-go/v3/serviceloader"
        "github.com/netcracker/qubership-core-lib-go/v3/security"
    )

    func init() {
        serviceloader.Register(1, &security.DummyToken{})
    }
    ```
 2. create client with the code: service.NewPlatformClientBuilder()
 3. Optionally turn on required cache
 4. invoke Build() method

#### Create client with all type of basic caches enabled
(Basic caches entites: Certificate, ConfigMap, Namespace, Route, Secret, Service)

```
service.NewPlatformClientBuilder().WithBasicCaches().Build()
```

#### Create client with all types of basic caches and [Gateway API](https://gateway-api.sigs.k8s.io/) route caches ([HTTPRoute](https://gateway-api.sigs.k8s.io/reference/api-types/httproute/), [GRPCRoute](https://gateway-api.sigs.k8s.io/reference/api-types/grpcroute/)) enabled

> Ensure you have sufficient permissions to operate (`get`, `list`, `watch`) with `gateway.networking.k8s.io/v1` entities (`HTTPRoute`, `GRPCRoute`).
> For HTTPRoute create/update/delete, also grant `get`, `list`, `watch`, `create`, `update`, `patch`, `delete` on `gateway.envoyproxy.io` `backendtrafficpolicies`. 

```
service.NewPlatformClientBuilder().WithBasicCaches().WithGatewayApiRoutesCaches.Build()
```


#### Create client with cache for Service and ConfigMap only

```
service.NewPlatformClientBuilder().
		WithServiceCache().
		WithConfigMapCache().
		Build()
```

#### Create client with custom rollout executor

The library allows rolling out deployments both sequentially and parallel. For parallel execution the library uses executor of fixed goroutines.
This allows to control the max amount of simultaneous rollouts the library can perform at any given time.
By default, the value is 32, but custom value can be specified during client creation.

##### Custom rollout parallelism level

```
service.NewPlatformClientBuilder().
		WithBasicCaches().
		WithRolloutParallelism(100).
		Build()
```

##### Run rollout in parallel
```
client, _ := service.NewPlatformClientBuilder().
		WithBasicCaches().
		Build()

ctx := context.Background()
var deploymentNames []string
platformService.RolloutDeploymentsInParallel(ctx, namespace, deploymentNames)
```

##### Run rollout sequentially
```
client, _ := service.NewPlatformClientBuilder().
		WithBasicCaches().
		Build()

ctx := context.Background()
var deploymentNames []string
platformService.RolloutDeployments(ctx, namespace, deploymentNames)
```

#### Blue Green detection mechanism for Ingress creation
Blue Green 2.0 requires Ingresses to be created with ingressClass 'bg.mesh.netcracker.com'
paas-mediation-client will detect BlueGreen mode automatically in the following cases:

1. You created client providing manually consul enabled, consul url and consul token
    ```
    client, err := service.NewPlatformClientBuilder().
        WithConsul(true, "http://consul:8500", "<consul-token>").
        Build()
    ```

2. You created client providing manually consul enabled, consul url only assuming consul token will be acquired automatically via M2M token
    ```
    client, err := service.NewPlatformClientBuilder().
        WithConsul(true, "http://consul:8500").
        Build()
    ```

3. You created client assuming consul enabled, consul url and consul token params will be acquired automatically via envs or properties
consul.enabled prop / CONSUL_ENABLED env
consul.url prop / CONSUL_URL env
consul.token prop / CONSUL_TOKEN env
    ```
    client, err := service.NewPlatformClientBuilder().Build()
    ```

