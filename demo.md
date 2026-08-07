# PatchMon — Project Plan

> A real-time infrastructure monitoring platform that watches your servers,
> containers, and cloud resources so you don't have to.

---

## Overview

PatchMon gives engineering teams **instant visibility** into their production
systems. It collects metrics, detects anomalies, and sends smart alerts — all
from a single lightweight agent. No more drowning in dashboards.

Key principles:

- *Ship fast, measure everything*
- *Alerts should be actionable, not noisy*
- *Zero-config where possible, full control when needed*

## Architecture

### High-Level Diagram

![PatchMon Architecture](./docs/architecture.png)

The system follows an **event-driven microservices** pattern:

1. **Agent** — lightweight Go binary deployed on each host
2. **Collector** — ingests metrics over gRPC, writes to TimescaleDB
3. **Detector** — runs anomaly detection models on incoming streams
4. **API Gateway** — serves the dashboard and public REST API
5. **Notifier** — dispatches alerts via Slack, PagerDuty, email, or webhook

### Data Flow

```
┌────────┐    gRPC     ┌───────────┐    Kafka    ┌──────────┐
│  Agent │───────────▸│ Collector │───────────▸│ Detector │
└────────┘            └───────────┘            └──────────┘
                            │                       │
                            ▾                       ▾
                      ┌──────────┐          ┌──────────┐
                      │ Timescale│          │ Notifier │
                      │    DB    │          └──────────┘
                      └──────────┘
```

## Tech Stack

| Layer        | Technology        | Notes                              |
|--------------|-------------------|------------------------------------|
| Agent        | Go 1.26           | Single static binary, ~8 MB        |
| Collector    | Go + gRPC         | Horizontal scaling via K8s         |
| Detector     | Python + NumPy    | Isolation forest anomaly detection |
| API Gateway  | Go + Fiber        | JWT auth, rate limiting            |
| Frontend     | React + Vite      | TypeScript, TailwindCSS            |
| Database     | TimescaleDB       | Time-series hypertables            |
| Queue        | Apache Kafka      | Event streaming backbone           |
| Deployment   | Docker + Helm     | Multi-cloud Kubernetes             |
| CI/CD        | GitHub Actions    | Lint → Test → Build → Deploy       |

## Milestones

### Phase 1 — Foundation *(Weeks 1–3)*

- [x] Repository setup and CI pipeline
- [x] Agent: collect CPU, memory, disk, network metrics
- [x] Collector: gRPC server with Kafka producer
- [x] TimescaleDB schema and migrations
- [ ] Basic REST API with health checks

### Phase 2 — Detection & Alerts *(Weeks 4–6)*

- [ ] Kafka consumer in Detector service
- [ ] Isolation forest model for CPU/memory anomalies
- [ ] Alert rule engine (threshold + ML hybrid)
- [ ] Notifier: Slack and email integrations
- [ ] Alert deduplication and silencing

### Phase 3 — Dashboard *(Weeks 7–9)*

- [ ] Auth: login, signup, OAuth (GitHub, Google)
- [ ] Dashboard: live metric charts with Recharts
- [ ] Host inventory view with health badges
- [ ] Alert history and acknowledgement flow
- [ ] Settings: notification channels, team management

### Phase 4 — Polish & Launch *(Weeks 10–12)*

- [ ] Agent auto-update mechanism
- [ ] Public documentation site (Astro + Starlight)
- [ ] Helm chart published to ArtifactHub
- [ ] Load testing: 10k agents, 1M metrics/min
- [ ] Security audit and penetration test
- [ ] **Launch on Product Hunt** :rocket:

## API Design

### Authentication

All endpoints require a Bearer token:

```bash
curl -H "Authorization: Bearer $TOKEN" \
     https://api.patchmon.dev/v1/hosts
```

### List Hosts

```json
GET /v1/hosts

{
  "hosts": [
    {
      "id": "h_29fka3",
      "hostname": "web-prod-01",
      "status": "healthy",
      "agent_version": "0.4.1",
      "last_seen": "2026-04-09T14:32:00Z",
      "tags": ["production", "web", "eu-west-1"]
    }
  ],
  "total": 142,
  "page": 1
}
```

### Create Alert Rule

```json
POST /v1/rules

{
  "name": "High CPU sustained",
  "metric": "cpu.usage_percent",
  "condition": {
    "operator": "gt",
    "value": 90,
    "duration": "5m"
  },
  "severity": "critical",
  "channels": ["slack-ops", "pagerduty-oncall"]
}
```

## Agent Configuration

The agent reads from `/etc/patchmon/agent.yaml`:

```yaml
server:
  endpoint: collector.patchmon.dev:443
  tls: true

collect:
  interval: 10s
  metrics:
    - cpu
    - memory
    - disk
    - network
    - docker    # optional: container metrics

labels:
  environment: production
  region: eu-west-1
  team: platform

logging:
  level: info
  format: json
```

## Code Example — Agent Metric Collection

```go
package collector

import (
    "context"
    "time"

    "github.com/shirou/gopsutil/v3/cpu"
    "github.com/shirou/gopsutil/v3/mem"
)

// Snapshot captures a point-in-time reading of system metrics.
type Snapshot struct {
    Timestamp  time.Time
    CPUPercent float64
    MemUsed    uint64
    MemTotal   uint64
}

func Collect(ctx context.Context) (*Snapshot, error) {
    cpuPct, err := cpu.PercentWithContext(ctx, 0, false)
    if err != nil {
        return nil, err
    }

    vm, err := mem.VirtualMemoryWithContext(ctx)
    if err != nil {
        return nil, err
    }

    return &Snapshot{
        Timestamp:  time.Now().UTC(),
        CPUPercent: cpuPct[0],
        MemUsed:    vm.Used,
        MemTotal:   vm.Total,
    }, nil
}
```

## Database Schema

```sql
CREATE TABLE IF NOT EXISTS metrics (
    time        TIMESTAMPTZ      NOT NULL,
    host_id     TEXT             NOT NULL,
    metric_name TEXT             NOT NULL,
    value       DOUBLE PRECISION NOT NULL,
    tags        JSONB
);

SELECT create_hypertable('metrics', 'time');

CREATE INDEX idx_metrics_host ON metrics (host_id, time DESC);
CREATE INDEX idx_metrics_name ON metrics (metric_name, time DESC);
```

## Estimated Costs

> These estimates assume a **small-to-medium deployment** with 200 hosts
> reporting metrics every 10 seconds.

| Resource              | Monthly Cost | Notes                        |
|-----------------------|-------------|------------------------------|
| 3x Collector (2 vCPU) | $180        | GKE e2-standard-2            |
| 1x Detector (4 vCPU)  | $120        | Needs CPU for ML inference   |
| TimescaleDB (100 GB)   | $95         | Managed, 90-day retention    |
| Kafka (3 brokers)      | $210        | Confluent Cloud Basic        |
| Ingress + LB           | $25         | GCP Cloud Load Balancer      |
| **Total**              | **~$630**   | Before reserved discounts    |

## Team

| Name              | Role              | GitHub                                        |
|-------------------|-------------------|-----------------------------------------------|
| Ibrahim Adha      | Lead Engineer     | [@ibrahimadha](https://github.com/ibrahimadha)|
| Alex Chen         | Backend Engineer  | [@alexc](https://github.com/alexc)            |
| Priya Sharma      | ML Engineer       | [@priyaml](https://github.com/priyaml)        |
| Jordan Kim        | Frontend Engineer | [@jordank](https://github.com/jordank)        |

## Links

- [PatchMon Website](https://patchmon.dev)
- [API Documentation](https://docs.patchmon.dev/api)
- [Status Page](https://status.patchmon.dev)
- [Go Agent Source](https://github.com/PatchMon/agent)
- [Helm Charts](https://github.com/PatchMon/helm-charts)

## License

PatchMon is licensed under the **Apache License 2.0**. See `LICENSE` for details.

---

*Last updated: April 2026*
