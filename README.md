# Woodpecker Kubernetes Runner

> A Kubernetes-native runner for Woodpecker CI with enhanced features and modern observability

[![Go Version](https://img.shields.io/badge/go-1.21+-blue.svg)](https://go.dev)
[![License](https://img.shields.io/badge/license-Apache%202.0-green.svg)](LICENSE)

## Overview

Woodpecker Kubernetes Runner is a re-implementation of Kubernetes execution capabilities for Woodpecker CI, inspired by [drone-runner-kube](https://github.com/drone-runners/drone-runner-kube) but built with modern Go practices and enhanced observability.

### Key Features

- **Kubernetes-Native Execution**: Run CI/CD pipelines as Kubernetes pods with full lifecycle management
- **Dynamic Namespace Creation**: Isolated namespaces per pipeline for multi-tenant clusters
- **Advanced Resource Management**: Pod-level requests and container-level limits for optimal scheduling
- **Flexible Volume Support**: EmptyDir, HostPath, and PersistentVolumeClaim for caching and artifacts
- **Secure Secret Handling**: Kubernetes secrets with automatic cleanup and masking support
- **Real-time Log Streaming**: Buffered log collection with graceful handling of container lifecycle
- **OpenTelemetry Integration**: Built-in distributed tracing and Prometheus metrics
- **gRPC API**: Type-safe API with REST gateway for compatibility
- **HCL Configuration**: Infrastructure-as-code approach to runner configuration

## What's Different?

This implementation reimplements drone-runner-kube functionality using a different technical approach:

### Original (drone-runner-kube)
- Synchronous pod operations with mutexes
- Environment variable configuration only
- Logrus for logging
- Custom RPC protocol
- Callback-based coordination

### Our Implementation
- **Event-driven architecture**: Goroutines and channels for concurrency
- **HCL configuration**: Version-controlled, type-safe config files
- **Modern observability**: OpenTelemetry tracing + Prometheus metrics + slog
- **gRPC API**: Protocol Buffers with auto-generated clients
- **Immutable state**: Snapshot-based pipeline state management
- **Go 1.21+ features**: Generics for type safety, improved error handling

## Architecture

```
┌─────────────────────────────────────────┐
│          Woodpecker Server              │
└──────────────┬──────────────────────────┘
               │ gRPC/REST API
               ▼
┌─────────────────────────────────────────┐
│    Kubernetes Runner (this project)     │
│  ┌─────────────────────────────────┐   │
│  │  API Server (gRPC + REST)       │   │
│  └─────────────┬───────────────────┘   │
│                │                         │
│  ┌─────────────▼───────────────────┐   │
│  │  Pipeline Executor              │   │
│  │  - Event Bus                    │   │
│  │  - Step Coordinator             │   │
│  │  - Resource Manager             │   │
│  └─────────────┬───────────────────┘   │
│                │                         │
│  ┌─────────────▼───────────────────┐   │
│  │  Kubernetes Client              │   │
│  │  - Pod Operations               │   │
│  │  - Secret Management            │   │
│  │  - Namespace Lifecycle          │   │
│  └─────────────┬───────────────────┘   │
└────────────────┼───────────────────────┘
                 │
                 ▼
        ┌────────────────┐
        │   Kubernetes   │
        │    Cluster     │
        └────────────────┘
```

## Installation

### Prerequisites

- Go 1.21 or later
- Kubernetes cluster (1.21+)
- kubectl configured
- Woodpecker CI server (1.6.0+)

### Build from Source

```bash
git clone https://github.com/vjranagit/woodpecker-kube-runner
cd woodpecker-kube-runner
make build
```

### Docker

```bash
docker build -t woodpecker-kube-runner:latest .
```

### Kubernetes Deployment

```bash
kubectl apply -f deployments/kubernetes/rbac.yaml
kubectl apply -f deployments/kubernetes/deployment.yaml
```

## Configuration

### HCL Configuration File

Create `runner.hcl`:

```hcl
server {
  address   = "0.0.0.0"
  port      = 8080
  grpc_port = 9090

  tls {
    enabled = false
  }
}

kubernetes {
  namespace          = "woodpecker"
  create_namespaces  = true
  namespace_prefix   = "woodpecker-"
  pod_timeout        = "5m"
  log_stream_delay   = "2s"

  resource_defaults {
    cpu_request     = 100      # 100m
    cpu_limit       = 1000     # 1 core
    memory_request  = 134217728  # 128Mi
    memory_limit    = 536870912  # 512Mi
    storage_request = 1073741824 # 1Gi
  }
}

runner {
  name     = "woodpecker-kube-runner-1"
  capacity = 10

  labels = {
    environment = "production"
    platform    = "kubernetes"
  }

  workspace_volume {
    type = "emptyDir"
    config = {}
  }
}

observability {
  logging {
    level  = "info"
    format = "json"
    output = "stdout"
  }

  metrics {
    enabled = true
    address = "0.0.0.0"
    port    = 9091
    path    = "/metrics"
  }

  tracing {
    enabled       = true
    endpoint      = "http://jaeger:4317"
    sampling_rate = 0.1
  }
}
```

### Environment Variables

Configuration can also be set via environment variables:

```bash
export WOODPECKER_SERVER_PORT=8080
export WOODPECKER_KUBERNETES_NAMESPACE=woodpecker
export WOODPECKER_RUNNER_CAPACITY=10
export WOODPECKER_OBSERVABILITY_LOGGING_LEVEL=debug
```

## Usage

### Run the Runner

```bash
./woodpecker-kube-runner --config runner.hcl
```

### Validate Configuration

```bash
./woodpecker-kube-runner validate --config runner.hcl
```

### Check Version

```bash
./woodpecker-kube-runner version
```

## Development

### Project Structure

```
.
├── cmd/
│   └── runner/          # Main application entry point
├── internal/
│   ├── api/             # gRPC and REST API
│   ├── compiler/        # Pipeline to K8s transformation
│   ├── config/          # Configuration management
│   ├── executor/        # Pipeline execution engine
│   ├── k8s/             # Kubernetes client abstraction
│   └── observability/   # Logging, metrics, tracing
├── pkg/
│   ├── types/           # Public types and interfaces
│   └── errors/          # Error definitions
├── configs/             # Example configurations
└── deployments/         # Kubernetes manifests
```

### Build Commands

```bash
# Build binary
make build

# Run tests
make test

# Run linter
make lint

# Generate code (protobuf, mocks)
make generate

# Run benchmarks
make bench
```

### Testing

```bash
# Unit tests
go test ./...

# Integration tests (requires k3s/kind)
make test-integration

# Coverage report
make coverage
```

## Observability

### Metrics

Prometheus metrics available at `:9091/metrics`:

- `woodpecker_pipelines_total` - Total pipelines executed
- `woodpecker_pipelines_duration_seconds` - Pipeline execution duration
- `woodpecker_steps_total` - Total steps executed
- `woodpecker_pods_created_total` - Kubernetes pods created
- `woodpecker_errors_total` - Error count by type

### Logging

Structured JSON logging with fields:

```json
{
  "time": "2024-01-15T10:30:00Z",
  "level": "info",
  "msg": "pipeline started",
  "pipeline_id": "abc123",
  "namespace": "woodpecker-abc123",
  "steps": 5
}
```

### Tracing

