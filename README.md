<div align="center">

```
 ██████╗  █████╗ ███████╗
 ██╔══██╗██╔══██╗██╔════╝
 ██████╔╝███████║█████╗  
 ██╔══██╗██╔══██║██╔══╝  
 ██║  ██║██║  ██║███████╗
 ╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝
```

**Remote Agent Executor**

*Eksekusi perintah di remote machine via SSH — dengan kecerdasan AI dan memori adaptif*

[![Go](https://img.shields.io/badge/Go-1.21+-00ADD8?logo=go)](https://golang.org)
[![MCP](https://img.shields.io/badge/MCP-Compatible-blueviolet)](https://modelcontextprotocol.io)
[![SQLite](https://img.shields.io/badge/Memory-SQLite-003B57?logo=sqlite)](https://sqlite.org)
[![License](https://img.shields.io/badge/License-MIT-green)](LICENSE)

</div>

---

## Apa itu RAE?

**RAE** (Remote Agent Executor) adalah CLI tool berbasis Go untuk mengeksekusi perintah dan playbook di remote machine melalui SSH — mirip Ansible, namun dengan kemampuan lebih:

- 🤖 **AI-Native**: Berjalan sebagai **MCP Server**, bisa dikontrol langsung oleh Gemini CLI, Claude, atau AI agent lainnya
- 🧠 **Adaptive Memory**: Menyimpan semua histori eksekusi di SQLite, belajar dari pola perintah Anda
- 🔍 **NLP Intent**: Mengenali maksud dari kalimat natural (Bahasa Indonesia & Inggris)
- ⚡ **Pure Go**: Tidak butuh Python, Ansible, atau dependency eksternal

---

## Arsitektur

```
┌─────────────────────────────────────────────────────────────────┐
│                        AI Agent Layer                           │
│   Gemini CLI / Claude / MCP Client                              │
└──────────────────────────┬──────────────────────────────────────┘
                           │ MCP Protocol (stdio JSON-RPC)
┌──────────────────────────▼──────────────────────────────────────┐
│                      RAE Core                                   │
│  ┌─────────────┐  ┌──────────────┐  ┌──────────────────────┐   │
│  │  CLI (cobra) │  │  MCP Server  │  │   Memory Engine      │   │
│  │  rae run     │  │  10 AI Tools │  │   SQLite + NLP       │   │
│  │  rae exec    │  │              │  │   Pattern + Anomaly  │   │
│  │  rae memory  │  └──────┬───────┘  └──────────────────────┘   │
│  └──────┬───────┘         │                                     │
│         └─────────────────▼─────────────────────────────────────┤
│                    Executor Engine                              │
│              Inventory → SSH Pool → Remote Host(s)             │
└─────────────────────────────────────────────────────────────────┘
```

### Alur AI Agent (Contoh)

```
User → Gemini: "update semua server"

Gemini → RAE: list_hosts()
  ← [localhost (alpine), web01 (ubuntu), db01 (ubuntu)]

Gemini → RAE: get_os_info(host="web01")
  ← {id: "ubuntu", version: "22.04"}

Gemini → RAE: run_command(host="web01", command="apt-get update && apt-get upgrade -y", sudo=true)
  ← stdout: "0 upgraded, 0 newly installed" | status: ok

Gemini → RAE: get_suggestions(host="web01", last_command="apt-get upgrade -y")
  ← "Biasanya setelah update, Anda restart nginx. Lakukan sekarang?"

Gemini → User: "Semua server berhasil diupdate ✓"
```

---

## Fitur

| Kategori | Fitur | Deskripsi |
|---|---|---|
| **Eksekusi** | SSH Executor | Koneksi SSH concurrent dengan connection pooling |
| | Playbook | Jalankan task YAML (shell, service, copy) |
| | Ad-hoc | Eksekusi perintah langsung ke host/group |
| | Dry-run | Preview task tanpa eksekusi |
| **Inventory** | YAML Inventory | Format kompatibel Ansible |
| | Group Pattern | Target host berdasarkan group (`webservers`, `all`) |
| | Variable | Variabel per host dan global |
| **AI / MCP** | MCP Server | 10 tools untuk AI agent via stdio |
| | Intent Learning | Ajarkan RAE: frasa → command |
| | Auto-learn | Belajar otomatis dari setiap eksekusi |
| **ML Engine** | NLP | TF-IDF + cosine similarity (Bahasa Indonesia + English) |
| | Pattern | Deteksi sequence command, beri saran |
| | Anomaly | Alert jika failure rate tinggi atau perilaku tidak biasa |
| **Memory** | SQLite Store | Histori semua eksekusi, auto-created |
| | Search | Cari histori dengan keyword atau NLP |
| | Stats | Statistik per host (success rate, avg duration) |

---

## Instalasi

### Prasyarat

- Go 1.21+
- SSH key atau password untuk remote host

### Build dari Source

```bash
git clone <repo-url>
cd remote-agent-execution

# Download dependencies
go mod tidy

# Build binary
go build -o rae .

# (Opsional) Install global
sudo cp rae /usr/local/bin/
```

### Verifikasi

```bash
rae --help
```

Output:
```
 ██████╗  █████╗ ███████╗
 ...

RAE (Remote Agent Executor) — Execute commands on remote machines via SSH.

Usage:
  rae [command]

Available Commands:
  exec        Execute an ad-hoc command on remote hosts
  mcp         Start RAE as an MCP server (for Gemini CLI, Claude, etc.)
  memory      Query and manage the event memory store
  ping        Test SSH connectivity to all hosts in inventory
  run         Execute a playbook against inventory
```

---

## Konfigurasi Inventory

Buat file `inventory.yaml` (format kompatibel Ansible):

```yaml
all:
  vars:
    ansible_user: ubuntu
    ansible_ssh_private_key_file: ~/.ssh/id_rsa

  hosts:
    localhost:
      ansible_host: 192.168.56.102
      ansible_user: alpine
      ansible_port: 22

    web01:
      ansible_host: 192.168.1.10
      ansible_user: ubuntu
      ansible_port: 22

    db01:
      ansible_host: 192.168.1.20
      ansible_user: ubuntu
      ansible_port: 22

  groups:
    webservers:
      hosts:
        - web01

    databases:
      hosts:
        - db01
```

> **Catatan**: `ansible_ssh_private_key_file` mendukung `~` expansion. Jika tidak diset, RAE akan mencoba key default (`~/.ssh/id_rsa`, `~/.ssh/id_ed25519`).

---

## CLI Commands

### Global Flags

```bash
rae [command] -i inventory.yaml   # Path ke inventory (default: inventory.yaml)
              --db /path/rae.db   # Path ke SQLite DB (default: ~/.rae/rae.db)
              -v                  # Verbose output
```

---

### `rae ping` — Test Konektivitas SSH

```bash
rae ping -i inventory.yaml
```

Output:
```
✓ localhost           192.168.56.102  (12ms)
✗ web01               192.168.1.10    — connection refused
```

---

### `rae exec` — Ad-hoc Command

```bash
# Jalankan di semua host
rae exec -i inventory.yaml "uptime"

# Jalankan di host/group tertentu
rae exec -i inventory.yaml -H webservers "df -h"
rae exec -i inventory.yaml -H localhost "hostname"

# Dengan sudo
rae exec -i inventory.yaml -H web01 --sudo "systemctl restart nginx"
```

Output:
```
TASK [uptime] ************************************************************
[localhost] ok: 16:19:33 up 2 days, 3:42, 1 user, load average: 0.15, 0.12, 0.09
```

---

### `rae run` — Jalankan Playbook

```bash
# Jalankan playbook
rae run -i inventory.yaml playbook.yaml

# Preview tanpa eksekusi
rae run --dry-run -i inventory.yaml playbook.yaml
```

#### Format Playbook

```yaml
---
- name: Setup Web Server
  hosts: webservers
  become: true          # Jalankan sebagai sudo
  tasks:
    - name: Install nginx
      shell: apt-get install -y nginx

    - name: Start nginx service
      service:
        name: nginx
        state: started

    - name: Copy config
      copy:
        src: ./nginx.conf
        dest: /etc/nginx/nginx.conf

- name: System Info
  hosts: all
  tasks:
    - name: Get OS info
      shell: cat /etc/os-release | grep PRETTY_NAME

    - name: Check disk
      shell: df -h /
```

#### Modules yang Didukung

| Module | Parameter | Contoh |
|---|---|---|
| `shell` | command string | `shell: uptime` |
| `service` | `name`, `state` (started/stopped/restarted) | `service: {name: nginx, state: started}` |
| `copy` | `src`, `dest` | `copy: {src: ./file, dest: /remote/path}` |

Output:
```
PLAY [Setup Web Server] **************************************************

TASK [Install nginx] *****************************************************
[web01] ok: Reading package lists...

TASK [Start nginx service] ***********************************************
[web01] ok: nginx started

PLAY RECAP ***************************************************************
web01                : ok=2    changed=0    failed=0    skipped=0
```

---

### `rae memory` — Manajemen Memori

RAE secara otomatis menyimpan semua eksekusi ke `~/.rae/rae.db`.

#### Tampilkan Histori

```bash
rae memory show
rae memory show --host localhost -n 50
```

Output:
```
ID   HOST                 STATUS     EXIT     TIMESTAMP           COMMAND
─────────────────────────────────────────────────────────────────────────
1    localhost            ok         0        2026-02-18 16:19    uptime
2    localhost            ok         0        2026-02-18 16:20    df -h /
3    web01                failed     1        2026-02-18 16:21    systemctl...
```

#### Cari Histori

```bash
rae memory search "nginx"
rae memory search "update" --host web01
```

#### Saran Command (ML)

```bash
rae memory suggest --host localhost
```

Output:
```
💡 Top commands for host 'localhost':

   1. [  5x] uptime
   2. [  3x] df -h /
   3. [  2x] systemctl status nginx

🧠 Learned intents (2):

  'update server'
  → apt-get update && apt-get upgrade -y (OS: ubuntu, used 3 times, last: 2026-02-18)
```

#### Statistik Host

```bash
rae memory stats --host localhost
```

Output:
```
📊 Stats for 'localhost':
  Total commands : 10
  Successful     : 9
  Failed         : 1
  Avg duration   : 245ms
  Failure rate   : 10.0%
```

---

## Integrasi AI Agent (MCP)

RAE berjalan sebagai **MCP Server** (Model Context Protocol), memungkinkan AI agent seperti Gemini CLI atau Claude untuk mengontrol remote host secara otonom.

### Menjalankan MCP Server

```bash
rae mcp -i inventory.yaml
```

Output ke stderr (tidak mengganggu protokol MCP):
```
RAE MCP Server started. Inventory: inventory.yaml
Hosts: [localhost web01 db01]
Tools: list_hosts, get_os_info, run_command, run_playbook,
       get_host_facts, get_host_events, search_memory,
       get_suggestions, get_anomalies, learn_intent
```

### Konfigurasi Gemini CLI

Edit `~/.gemini/settings.json`:

```json
{
  "mcpServers": {
    "rae": {
      "command": "/usr/local/bin/rae",
      "args": ["mcp", "-i", "/home/user/inventory.yaml"]
    }
  }
}
```

Atau gunakan file contoh yang sudah disediakan:

```bash
# Edit path sesuai sistem Anda
cat examples/gemini-mcp.json
```

### Daftar MCP Tools (10 Tools)

| Tool | Parameter | Deskripsi |
|---|---|---|
| `list_hosts` | `group?` | List semua host/group di inventory |
| `get_os_info` | `host` | Info OS: release, uname, hostname |
| `run_command` | `host`, `command`, `sudo?`, `user_intent?` | Eksekusi shell command + auto-learn intent |
| `run_playbook` | `playbook_file` | Jalankan playbook YAML |
| `get_host_facts` | `host` | CPU, RAM, disk, uptime lengkap |
| `get_host_events` | `host?`, `limit?`, `since?` | Histori eksekusi dari memory |
| `search_memory` | `query`, `host?` | Cari histori dengan NLP + keyword |
| `get_suggestions` | `host?`, `intent?`, `last_command?` | Saran command berbasis pola & NLP |
| `get_anomalies` | `host` | Deteksi anomali dari histori host |
| `learn_intent` | `phrase`, `command`, `host_os?` | Ajarkan RAE frasa → command baru |

### Contoh Penggunaan via Gemini CLI

Setelah dikonfigurasi, Anda bisa berbicara natural dengan Gemini:

```
> "cek semua server masih hidup"
→ RAE: ping semua host, laporkan status

> "update server web01"
→ RAE: get_os_info → pilih apt/yum → run_command → simpan ke memory

> "ada masalah apa di localhost?"
→ RAE: get_anomalies → get_host_events → analisis & laporkan

> "ajarkan: 'restart web' = systemctl restart nginx"
→ RAE: learn_intent → tersimpan, dikenali di sesi berikutnya
```

---

## ML & Memory Engine

### NLP Intent Recognition

RAE mempelajari maksud dari kalimat natural menggunakan:

- **Tokenizer**: Hapus stop words Bahasa Indonesia + Inggris
- **TF-IDF**: Representasi vektor dari frasa dan intent
- **Cosine Similarity**: Cocokkan query baru dengan intent tersimpan
- **Frequency Boost**: Intent yang sering dipakai diprioritaskan

```bash
# Ajarkan intent baru
rae mcp  # lalu via AI: learn_intent(phrase="restart web", command="systemctl restart nginx", host_os="ubuntu")

# Atau via MCP tool langsung dari AI agent
```

### Pattern Learning

- Deteksi command yang paling sering dijalankan per host
- Deteksi **sequence**: command A sering diikuti command B
- Saran otomatis: *"Setelah `apt-get upgrade`, biasanya Anda menjalankan `systemctl restart nginx`"*

### Anomaly Detection

| Tipe | Kondisi | Severity |
|---|---|---|
| High failure rate | >30% command gagal | 🟡 Medium |
| Consecutive failures | ≥3 gagal berturut dalam 1 jam | 🔴 High |
| Unusual command | Command tidak pernah ada di histori | 🟢 Low |

### Memory Store (SQLite)

Database otomatis dibuat di `~/.rae/rae.db`. Schema:

```sql
-- Histori semua eksekusi
CREATE TABLE events (
    id         INTEGER PRIMARY KEY,
    host       TEXT,
    command    TEXT,
    output     TEXT,
    exit_code  INTEGER,
    status     TEXT,      -- ok | failed
    user_input TEXT,      -- kalimat asli dari user (untuk NLP)
    duration   INTEGER,   -- milliseconds
    timestamp  DATETIME
);

-- Intent yang dipelajari
CREATE TABLE intents (
    id        INTEGER PRIMARY KEY,
    phrase    TEXT,       -- "update server", "restart nginx"
    command   TEXT,       -- command yang dieksekusi
    host_os   TEXT,       -- ubuntu / centos / alpine
    frequency INTEGER,
    last_used DATETIME
);
```

---

## Struktur Project

```
remote-agent-execution/
├── cmd/
│   ├── root.go          # CLI entry point, global flags
│   ├── commands.go      # ping, exec, run, memory subcommands
│   └── mcp.go           # `rae mcp` subcommand
├── internal/
│   ├── inventory/
│   │   └── inventory.go # Parser YAML inventory (Ansible-compatible)
│   ├── playbook/
│   │   └── playbook.go  # Parser YAML playbook (shell, service, copy)
│   ├── ssh/
│   │   └── client.go    # SSH client + connection pool
│   ├── executor/
│   │   └── executor.go  # Engine eksekusi (concurrent per host)
│   ├── memory/
│   │   └── store.go     # SQLite event store
│   ├── ml/
│   │   ├── nlp.go       # NLP: tokenize, TF-IDF, intent matching
│   │   └── pattern.go   # Pattern learning + anomaly detection
│   ├── mcp/
│   │   └── server.go    # MCP server (10 tools)
│   └── output/
│       └── output.go    # Colored terminal output
├── examples/
│   ├── manifest.yaml    # Contoh inventory (localhost alpine)
│   ├── playbook.yaml    # Contoh playbook (update + nginx setup)
│   └── gemini-mcp.json  # Konfigurasi Gemini CLI
├── main.go
├── go.mod
└── rae                  # Binary hasil build
```

---

## Dependencies

| Package | Fungsi |
|---|---|
| `golang.org/x/crypto/ssh` | SSH client |
| `github.com/spf13/cobra` | CLI framework |
| `gopkg.in/yaml.v3` | YAML parser |
| `github.com/fatih/color` | Terminal colors |
| `github.com/mark3labs/mcp-go` | MCP server SDK |
| `modernc.org/sqlite` | SQLite embedded (pure Go, no CGO) |

> **Catatan**: Semua ML diimplementasi **pure Go** — tidak butuh Python, TensorFlow, atau service eksternal. SQLite embedded langsung di binary.

---

## Contoh Lengkap: Setup Server Baru

```bash
# 1. Buat inventory
cat > my-inventory.yaml << EOF
all:
  hosts:
    myserver:
      ansible_host: 192.168.56.102
      ansible_user: alpine
      ansible_port: 22
EOF

# 2. Test koneksi
rae ping -i my-inventory.yaml

# 3. Cek info OS
rae exec -i my-inventory.yaml -H myserver "cat /etc/os-release"

# 4. Jalankan playbook setup
rae run -i my-inventory.yaml examples/playbook.yaml

# 5. Lihat histori eksekusi
rae memory show --host myserver

# 6. Aktifkan AI agent (Gemini CLI)
rae mcp -i my-inventory.yaml
# Lalu di Gemini: "cek status semua service di myserver"
```

---

## Troubleshooting

### SSH Connection Refused
```bash
# Pastikan SSH service berjalan di remote host
# Cek port dan firewall
rae ping -i inventory.yaml
```

### Permission Denied (SSH Key)
```bash
# Pastikan key ada dan permission benar
chmod 600 ~/.ssh/id_rsa
# Atau set di inventory:
# ansible_ssh_private_key_file: /path/to/key
```

### MCP Server Tidak Terdeteksi Gemini
```bash
# Pastikan path binary benar di settings.json
which rae  # cek lokasi binary
# Test manual:
rae mcp -i inventory.yaml
```

### Database Error
```bash
# Hapus dan buat ulang DB
rm ~/.rae/rae.db
rae memory show  # auto-create DB baru
```

---

## Lisensi

MIT License — bebas digunakan dan dimodifikasi.
