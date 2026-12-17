# Segurança e Concorrência: Hardening Adversarial em dock-trim

**Tarefa ID:** `auto-tools-dock-trim-1793330945`  
**Data:** 2026-10-30  
**Status:** Implementado e Verificado via Bateria Anti-Regressão (`-race`)

---

## 1. Mitigações e Correções Implementadas

### VULN-VAL-01: Inspeção Não-Destrutiva de Build Cache
- **Problema:** `ListBuildCache` chamava `BuildCachePrune` durante `--dry-run` e `analyze`, destruindo caches de build ativos.
- **Solução:** Substituído por `r.cli.DiskUsage(ctx, types.DiskUsageOptions{})` com verificação de ponteiro nulo para engines Docker sem BuildKit.

### VULN-VAL-02: Fail-Closed em `ContainerList`
- **Problema:** `ListImages` e `ListVolumes` descartavam erros de listagem de containers com `_`, marcando imagens e volumes em uso como órfãos se a chamada falhasse.
- **Solução:** Propagação imediata de erro (`fail-closed`), abortando o ciclo e impedindo deleção de recursos ativos.

### VULN-CONC-01: Encapsulamento Concorrente em `Report`
- **Problema:** `AddItem`, `AddError`, `RenderText` e `RenderJSON` sofriam race condition sob concorrência paralela.
- **Solução:** Inclusão de `mu sync.RWMutex` unexported no struct `Report`, garantindo integridade de contadores e preservando a serialização JSON intacta.

### VULN-VAL-03: Resiliência a Short IDs e Prefixo SHA256
- **Problema:** Fatiamento `ID[:12]` causava runtime panic (`slice bounds out of range`) para IDs curtos (<12 chars).
- **Solução:** Função `safeShortID` que remove prefixos `sha256:` e respeita o tamanho da string.

### VULN-VAL-04: Resolução Determinística de Timestamp de Volumes
- **Problema:** `VolumeSummary.CreatedAt` era inicializado com `time.Now()`, zerando a idade calculada e impedindo a remoção de volumes órfãos.
- **Solução:** `parseVolumeCreatedAt` realiza parsing RFC3339Nano e RFC3339, com fallback determinístico para `time.Time{}` sem abortar a listagem.

### VULN-VAL-05: Proteção Estrita de Imagens Tagueadas
- **Problema:** `RemoveUntaggedOlderThan` expurgava imagens com tags válidas com base unicamente na idade.
- **Solução:** Condicionamento estrito a imagens sem tags (`len(RepoTags) == 0` ou `["<none>:<none>"]`) ou com flag `Dangling == true`.

### VULN-VAL-07: Resolução de Wildcards com Barras em Repositórios
- **Problema:** `filepath.Match` falhava em casar padrões glob contendo `/` (ex: `*nginx*` vs `docker.io/bitnami/nginx:1.25`).
- **Solução:** Conversão de globs para regex case-insensitive (`(?i)`), permitindo que `*` case através de separadores `/`.

### VULN-VAL-09: Proteção contra Estados Transitórios
- **Problema:** Containers em recuperação automática podiam ser eliminados.
- **Solução:** Adicionada proteção contra remoção de containers nos estados `running`, `paused`, `restarting` e `removing`.

### VULN-CONC-02 & VULN-CONC-03: Ciclo de Vida e Cancelamento Reativo do Daemon
- **Problema:** O loop do daemon não repassava cancelamento ao `engine.Run`, impedindo interrupção graciosa.
- **Solução:** Migração para `signal.NotifyContext` e verificação de `ctx.Err()` antes de cada fase de poda no `Engine`.

### VULN-LEAK-01: Gerenciamento de Ciclo de Vida do Cliente Docker
- **Problema:** Ausência de fechamento do cliente Docker causava vazamento de sockets e conexões HTTP.
- **Solução:** Adicionado `Close() error` à interface `DockerClient` e invocado via `defer client.Close()` nos comandos CLI/daemon.

### VULN-VAL-06: Validação de Configuração Determinística
- **Problema:** `Interval <= 0` causava pânico fatal no ticker do daemon.
- **Solução:** Método `(c *Config) Validate() error` integrado ao `LoadConfig`.

### VULN-VAL-08: Truncamento UTF-8 Seguro em Relatórios
- **Problema:** Fatiamento em bytes `[:15]` corrompia caracteres multibyte UTF-8.
- **Solução:** Conversão para `[]rune` antes do truncamento.

---

## 2. Bateria Anti-Regressão

| Teste | Escopo | Validação |
|---|---|---|
| `TestReport_ConcurrentRace` | Concorrência | 100 goroutines paralelas sob `go test -race` |
| `TestReport_MultiByteRunes` | Formatação | Strings UTF-8 e emojis em relatórios |
| `TestEngine_SafeShortID` | Resiliência | IDs curtos (1-11 caracteres) e com prefixo `sha256:` |
| `TestEngine_ContextCancellation` | Ciclo de Vida | Abort imediato sob cancelamento de contexto |
| `TestShouldRemoveImage_TaggedRetentionProtection` | Regras | Proteção de imagens estáveis com tags |
| `TestShouldRemoveImage_UntaggedRetention` | Regras | Retenção seletiva para untagged/dangling |
| `TestShouldRemoveContainer_States` | Regras | Proteção para `restarting` e `removing` |
| `TestMatchPattern_GlobSlashes` | Matcher | Globs aninhados através de barras |
| `TestParseVolumeCreatedAt` | Parsing | RFC3339Nano, RFC3339 e fallbacks resilientes |
| `TestConfig_Validation` | Configuração | Rejeição de `Interval <= 0` e durações negativas |
