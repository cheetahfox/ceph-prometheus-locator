# ceph-prometheus-locator

This project is half programming practice and half solving a real problem. 

## What even is this thing?

This is an extremely opinionated way to solve the problem of using Ceph's built-in 
monitoring externally from the Ceph dashboards. This allows me scrape the data sources
that Ceph manages automatically and then store the metrics in an external Prometheus 
compatible TSDB (in my case Thanos). 

The central problem this simple service solves is locating the node that is currently
running the Ceph managed Prometheus HTTP Service Discovery. Ironically this service 
finds on which node the Prometheus service discovery is currently running. It provides 
a known and unchanging http end-point that can be configured in external systems so 
Prometheus can find and scrape the services configured by Ceph. Since Ceph is managing
the services, they can and do change unexpectantly from the perspective of an outside 
source scraping the metrics.

## Running

This service is intended to be run in Kubernetes. It features health and readiness checks.
But this should be able to be run in any container runtime. 

## Configuration 

This service consumes a static config file that provides a list of possible locations 
where the Prometheus SD service is running. The repo includes an example which you can 
customize for your purposes. Configuration is read once at startup, so the config file is
not re-read while running. 

It also supports several environment variables to make changes to default runtime 
behavior.

| Variable          | Default | Options    |
| ----------------- | ------- | ---------- | 
| DEBUG             | False   | True/False |
| REFRESH_INTERVAL  | 60      | Seconds    |
| LOCATOR_CONFIG    | config.json | file   |
| HOST_DOMAIN       | (unset) | DNS domain suffix for the active host |
| DASHBOARD_PORT    | 8443    | TCP port of the Ceph dashboard |
| DASHBOARD_SCHEME  | https   | `http` or `https` |

## Ceph dashboard redirect

Ceph runs its dashboard on whichever manager node is currently active, so a bookmark to
one node goes stale the first time the manager moves. `GET /dashboard` redirects to the
dashboard on the node this service sees as active:

```
$ curl -i http://<DNS Or Ip Address>:8080/dashboard
HTTP/1.1 302 Found
Location: https://192.168.66.69:8443/
Cache-Control: no-store
```

`GET /api/v1/dashboard` answers with the same target as JSON, `{"url":
"https://192.168.66.69:8443/"}`, for tools that would rather build the link themselves.
Both answer 404 while no manager is active. The redirect is marked `no-store` because the
active node can change without notice.

The port and scheme come from `DASHBOARD_PORT` and `DASHBOARD_SCHEME`, not from
`config.json`; the ports listed there belong to the services being located, and the
dashboard always listens on its own. Ceph serves the dashboard with a self-signed
certificate by default, so expect a certificate warning in the browser unless you have
installed your own.

If your `config.json` holds cluster-internal hostnames that your browser cannot resolve,
`HOST_DOMAIN` is applied to the redirect host the same way it is applied to
service-discovery targets: the first label is kept and the rest replaced, so
`merope.pleaides` becomes `merope.cheetahfox.com`. IP addresses are left as they are.

The `/sd/prometheus/sd-config` endpoint fetches the active manager's service-discovery
response. When `HOST_DOMAIN` is set, it keeps each advertised target's first DNS label
and replaces the rest of its hostname with the configured domain. For example,
`atlas.pleaides:9283` becomes `atlas.cheetahfox.com:9283` with
`HOST_DOMAIN=cheetahfox.com`. IP-address targets are left unchanged.


## Example Prometheus config

And the prom config looks like:

```yaml
        - job_name: ceph-node
          honor_timestamps: true
          scrape_interval: 10s
          scrape_timeout: 10s
          metrics_path: /metrics
          scheme: http
          follow_redirects: true
          enable_http2: true
          relabel_configs:
          - source_labels: [__address__]
            separator: ;
            regex: (.*)
            target_label: cluster
            replacement: 783974-BDA3422
            action: replace
          http_sd_configs:
          - follow_redirects: true
            enable_http2: true
            refresh_interval: 1m
            url: http://<DNS Or Ip Address>/sd/prometheus/sd-config?service=node-exporter
```
