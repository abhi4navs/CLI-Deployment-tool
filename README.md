# 🚀 Go CLI Deployment Tool

A powerful, concurrent, and automated deployment tool built in Go. It allows you to define multi-server deployments, execute commands over SSH in parallel, perform health checks, and automatically roll back on failures. 

It comes with both a **Command-Line Interface** and a **Modern Web Dashboard**!

---

## ✨ Features

- **Concurrent Execution**: Deploys to multiple servers simultaneously using Goroutines.
- **Modern Web Dashboard**: Monitor deployments and live logs in real-time via Server-Sent Events (SSE).
- **YAML Configuration**: Define your infrastructure and deployment phases (pre-deploy, deploy, post-deploy) declaratively.
- **Automated Rollbacks**: Reverses completed steps automatically if any command or health check fails.
- **Intelligent Health Checks**: Built-in HTTP and TCP validations with retry logic to ensure your services are actually running.
- **Tag-based Targeting**: Execute specific commands only on specific servers (e.g., run database migrations only on the primary db server).
- **Dry-Run Mode**: Safely preview what commands will execute without actually running them.

---

## 📦 Installation

Ensure you have [Go](https://go.dev/dl/) installed.

Clone the repository and build the binary:

```bash
git clone https://github.com/abhi4navs/CLI-Deployment-tool.git
cd CLI-Deployment-tool
go mod tidy
go build -o deployer .
```

---

## 💻 Usage

The tool operates based on a configuration file (default is `deploy.yaml`). See the included `deploy.yaml` for a complete example.

### Web Dashboard
Start the local HTTP server and view the modern Glassmorphic dashboard:
```bash
./deployer server --port 8080
```
Then open `http://localhost:8080` in your web browser.

### Command-Line Interface
If you prefer the terminal, you can interact with the CLI directly:

**Validate Configuration**
Check if your `deploy.yaml` is properly formatted:
```bash
./deployer validate --config deploy.yaml
```

**Check Infrastructure Health**
Run the configured health checks against your live servers without deploying:
```bash
./deployer status --config deploy.yaml
```

**Run Deployment**
Execute the full deployment pipeline:
```bash
# Preview the pipeline safely:
./deployer deploy --dry-run

# Run the actual deployment:
./deployer deploy
```

---

## ⚙️ Configuration (`deploy.yaml`)

Your configuration file defines your infrastructure, credentials, and the commands to run.

```yaml
name: "my-web-app"
description: "Deploy the web application to production servers"

servers:
  - name: "web-01"
    host: "192.168.1.10"
    user: "deploy"
    key_path: "~/.ssh/id_rsa"
    tags: ["web"]

deploy:
  - name: "Pull latest code"
    command: "cd /var/www/app && git pull origin main"
  
  - name: "Restart application"
    command: "sudo systemctl restart my-web-app"

health_check:
  enabled: true
  checks:
    - name: "HTTP endpoint"
      type: "http"
      endpoint: "http://192.168.1.10:3000/health"
      expected_status: 200

rollback:
  - name: "Stop application"
    command: "sudo systemctl stop my-web-app"
```

## 📄 License
MIT License
