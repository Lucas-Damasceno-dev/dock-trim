# dock-trim 🧹

> Coletor de lixo inteligente e automatizado para Docker em Go.

`dock-trim` conecta diretamente ao Docker daemon local para identificar, auditar e recuperar gigabytes de espaço em disco ocupados por containers parados, imagens órfãs/dangling, volumes anônimos e build caches obsoletos — com regras granulares de retenção, modo `--dry-run` não-destrutivo e modo daemon com loop agendado.

---

## ⚡ Recursos Principais

- 🛡️ **Zero Destruição Acidental & Fail-Closed:** Modo `--dry-run` / `analyze` para simulação estritamente read-only (via `DiskUsage` sem prune); fail-closed imediato se a listagem de containers falhar para nunca podar ativos em uso.
- 📦 **Regras de Retenção Granulares (`dock-trim.yaml`):**
  - **Containers:** Proteção de containers ativos e em transição (`running`, `paused`, `restarting`, `removing`). Filtros por tempo parado (`remove_stopped_older_than: 24h`), exit code (`remove_exited_non_zero`) e whitelist por nomes (`postgres`, `redis`, `k8s_*`) ou labels (`dock-trim.keep=true`).
  - **Imagens:** Limpeza de camadas dangling (`<none>:<none>`), retenção das N mais recentes por repositório (`keep_latest_n`) e proteção por patterns glob com suporte a namespaces (`base-*`, `org/*`, `*/service:*`).
  - **Volumes:** Identificação estrita de volumes anônimos via hash hexadecimal de 64 caracteres e timestamps reais RFC3339; preservação de volumes nomeados (`*_data`, `*_db`).
  - **BuildKit Cache:** Limpeza inteligente por idade ou cota máxima em bytes, com inspeção não-destrutiva.
- 🔒 **Concorrência & Robustez:** Thread-safe para agregação de relatórios (`sync.Mutex`), truncamento resiliente de IDs (`SafeShortID`) e validação estrita de configuração contra intervalos e durações negativos.
- 🔄 **Modo Daemon:** Execução periódica em background (ex: a cada 6h) com desligamento gracioso (`SIGINT`/`SIGTERM`) e fechamento limpo do cliente Docker (`Close()`).
- 📊 **Relatórios em Terminal & JSON:** Tabela formatada com tamanho humanizado (KB, MB, GB) e saída estruturada para pipelines CI/CD.

---

## 🛠️ Instalação e Build

Requisitos: Go 1.22+ e Docker rodando localmente.

```bash
# Compilar binário
make build

# Gerar arquivo de configuração padrão
make init-config
```

---

## 🚀 Uso

### 1. Analisar espaço recuperável (Dry-Run seguro)
```bash
./bin/dock-trim analyze
```

### 2. Executar limpeza pontual
```bash
./bin/dock-trim run --config dock-trim.yaml
```

### 3. Rodar como Daemon em Background
```bash
./bin/dock-trim daemon --config dock-trim.yaml
```

### 4. Saída JSON (para automações e monitoramento)
```bash
./bin/dock-trim run --json
```

---

## ⚙️ Exemplo de Configuração (`dock-trim.yaml`)

```yaml
interval: 6h
dry_run: false
log_format: text

containers:
  enabled: true
  remove_stopped_older_than: 24h
  remove_exited_non_zero: true
  exclude_names:
    - "postgres"
    - "redis"
    - "mysql"
    - "k8s_*"
  exclude_labels:
    - "dock-trim.keep=true"
    - "preserve=true"

images:
  enabled: true
  remove_dangling: true
  remove_untagged_older_than: 72h
  keep_latest_n: 3
  exclude_patterns:
    - "base-*"
    - "production*"

volumes:
  enabled: true
  remove_anonymous_only: true
  remove_unused_older_than: 48h
  exclude_names:
    - "*_data"
    - "*_db"

build_cache:
  enabled: true
  keep_duration: 168h # 7 dias
  max_cache_bytes: 10737418240 # 10 GB
  prune_all: false
```

---

## 🧪 Testes

```bash
make test
```

Testes unitários cobrem o motor de regras, retenção temporal, proteção por labels/patterns e simulação de dry-run via mock client do Docker.

---

## 📄 Licença

MIT © [Lucas Damasceno](https://github.com/Lucas-Damasceno-dev)
