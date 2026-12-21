# Desinstalar apps: plano de implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Remover um app do macOS e tudo que é dele, sem tocar no que não é, pelo app e pela CLI.

**Architecture:** Um pacote Go novo, `core/internal/apps`, lista os apps, associa os arquivos, valida e remove. Ele pede ao Finder que mova cada item para a Lixeira. A CLI expõe três comandos em JSON, e o app em Swift mostra duas telas novas sobre eles.

**Tech Stack:** Go 1.24 sem dependências, `plutil`, `codesign` e `osascript` do macOS, SwiftUI (macOS 14+).

**Spec:** `docs/superpowers/specs/2026-12-21-desinstalar-apps-design.md`

## Global Constraints

- Nenhuma dependência nova, em Go ou Swift. `make cli-all` continua compilando para macOS, Linux e Windows.
- Fora do macOS, os três comandos novos saem com código 1 e a mensagem `only available on macOS`.
- **Substituído depois da execução:** o padrão passou a apagar direto, e a Lixeira virou opção (ver "Mudança de 2026-12-21" no desenho).
- Tudo vai para a Lixeira. Nada é apagado em definitivo. Em pasta que o usuário não pode gravar, o Finder apaga em definitivo: nunca chamá-lo ali.
- Serviços de `/Library` e `MatchInfo` são só informativos: nunca marcados, nunca movidos.
- Nada desta função entra em `RunFullScan`, `last_scan.json`, "Limpar o seguro", limpeza diária ou totais.
- Textos visíveis em português e inglês: `cfg.Tr(pt, en)` no Go e `L10n` no Swift.
- Testes usam pastas temporárias e um movedor falso. Nenhum teste toca em `/Applications`, `~/Library` ou na Lixeira reais.
- Os testes que usam `plutil` ou `codesign` começam com `if runtime.GOOS != "darwin" { t.Skip() }`.
- Commits em português, só com a autoria do usuário.

**Comandos de verificação**

- Rápido, a cada tarefa: `cd core && go vet ./... && go test ./internal/apps/ ./internal/scanner/`
- Completo, nas tarefas 5 e 8. O pacote `cleaner` leva 75 s, então roda em dois processos simultâneos:

```bash
cd core && go build ./... || exit 1
go test ./internal/apps/ ./internal/scanner/ & a=$!
go test ./internal/cleaner/ -run 'Worktree|Removal' & b=$!
go test ./internal/cleaner/ -skip 'Worktree|Removal' & c=$!
r=0; for p in $a $b $c; do wait $p || r=1; done; exit $r
```

## Review Focus

1. App com `Info.plist` ausente ou quebrado: aparece na lista, e só o próprio `.app` é oferecido. Um identificador vazio nunca associa dados. (Tarefa 2)
2. Pasta de dados que é link simbólico, por exemplo para um disco externo: não é oferecida nem movida. (Tarefa 3)
3. Nome com aspas, acento, espaço ou parênteses, como `T3 Code (Beta)`: chega intacto ao Finder. (Tarefa 4)
4. Seleção de um plano que já foi trocado por outro: nada é removido, e a mensagem pede para abrir o app de novo. (Tarefa 4)
5. Só os dados marcados, com o app ainda aberto: recusado, igual a quando o app está marcado. (Tarefa 4)

## Arquivos

| Arquivo | Responsabilidade |
|---|---|
| `core/internal/apps/apps.go` | Tipos, pastas de busca e lista de apps |
| `core/internal/apps/match.go` | O que pertence a um app e o que é sobra |
| `core/internal/apps/uninstall.go` | Validação, ordem de remoção e pendências |
| `core/internal/apps/finder.go` | Chamadas ao macOS: Finder, `ps`, `launchctl` |
| `core/internal/apps/*_test.go` | Testes, com `helpers_test.go` para montar apps falsos |
| `core/internal/platform/platform_*.go` | `OwnedByUser`, `CanWrite` |
| `core/internal/model/types.go`, `cleaner/cleaner.go` | `TrashedBytes` e registro no histórico |
| `core/cmd/take4prune/apps.go` | Comandos `apps`, `leftovers` e `uninstall` |
| `apps/macos/.../PruneStore+Uninstall.swift` | Chamadas ao motor e fechamento do app |
| `apps/macos/.../Views/UninstallView.swift`, `UninstallDetailView.swift` | Lista e detalhe |

---

### Task 1: Provar a rota pelo Finder

Só roda com o usuário presente. Não gera código. Dona: sessão principal.

**Files:**
- Modify: `docs/superpowers/specs/2026-12-21-desinstalar-apps-design.md` (seção Riscos, com o resultado)

**Interfaces:**
- Produces: o script abaixo confirmado, os códigos de erro reais e a decisão de seguir com a rota principal ou com o plano B.

- [x] **Step 1: Salvar o script na pasta temporária da sessão, como `trash.applescript`**

```applescript
on run argv
	with timeout of 600 seconds
		tell application "Finder" to set moved to delete ((POSIX file (item 1 of argv)) as alias)
		return POSIX path of (moved as alias)
	end timeout
end run
```

- [x] **Step 2: Testar com um arquivo descartável chamado `teste "é" (1).txt`**

Run: `osascript trash.applescript "<caminho>"`
Expected: imprime um caminho dentro de `~/.Trash`. O macOS pode pedir permissão para controlar o Finder.

- [x] **Step 3: Avisar o usuário e testar com o Urban VPN Desktop, primeiro cancelando a senha**

Antes, confirmar com `ps` que ele está fechado. Expected: erro no `osascript`, app no lugar. Anotar o código (esperado: `-128`).

- [x] **Step 4: Repetir digitando a senha, depois usar "Colocar de Volta" no Finder**

Expected: o app sai de `/Applications`, vai para `~/.Trash` e volta ao lugar. Perguntar ao usuário se ele quer o app restaurado ou na Lixeira.

- [x] **Step 5: Testar um serviço falso em `/Library`**

O usuário roda `sudo touch /Library/LaunchDaemons/com.take4.prune.teste.plist`. Mover pelo mesmo script. Expected: pede senha e move para a Lixeira.

- [x] **Step 6: Registrar o resultado no desenho e commitar**

Se os passos 3 a 5 falharem, parar e avisar o usuário. O plano B do desenho muda duas coisas: `Item.NeedsPassword` passa a impedir a seleção (Tarefas 4 e 7), e `System.Trash` usa `platform.MoveToTrash`.

---

### Task 2: Listar os apps

**Files:**
- Create: `core/internal/apps/apps.go`, `core/internal/apps/apps_test.go`, `core/internal/apps/helpers_test.go`
- Modify: `core/internal/platform/platform_darwin.go`, `platform_linux.go`, `platform_windows.go`

**Interfaces:**
- Consumes: `scanner.RunCommand`, `scanner.DirSizeBounded`, `platform.HomeDir`.
- Produces:

```go
type Match string
const (
	MatchApp Match = "app"; MatchExact Match = "exact"; MatchName Match = "name"
	MatchService Match = "service"; MatchInfo Match = "info"; MatchLeftover Match = "leftover"
)
type App struct {
	Name, Path, BundleID string // json: name, path, bundle_id
	SizeBytes     int64         // json: size_bytes; app + itens marcados por padrão
	NeedsPassword bool          // json: needs_password
	Cask          string        // json: cask,omitempty
	names, ids, groups, helpers []string // não exportados: usados pela associação
}
type Item struct {
	ID, Name, Path, Folder string // json: id, name, path, folder; Folder ex.: "Application Support"
	Match         Match  // json: match
	SizeBytes     int64  // json: size_bytes
	Unreadable    bool   // json: unreadable,omitempty
	Selected      bool   // json: selected
	NeedsPassword bool   // json: needs_password,omitempty
	Warning       string // json: warning,omitempty
	AppName       string // json: app_name,omitempty; usado nas pendências
}
type Plan struct {
	App   *App   // json: app,omitempty; nil nas sobras
	Items []Item // json: items
}
type Roots struct {
	Apps, SystemApps         []string
	Home, Library, SysLibrary, Caskroom string
}
func DefaultRoots() Roots
func Discover(r Roots) []App // sem tamanhos; ordem por nome
func itemID(path string) string // "app_" + 16 hex de sha256(path)
// platform:
func OwnedByUser(path string) bool // Windows: true
func CanWrite(dir string) bool     // access(2) com W_OK; Windows: true
```

`DefaultRoots`: `Apps` = `/Applications`, `~/Applications`; `SystemApps` = `/System/Applications`, `/System/Applications/Utilities`, `/System/Library/CoreServices`; `SysLibrary` = `/Library`; `Caskroom` = `/opt/homebrew/Caskroom`, ou `/usr/local/Caskroom` se o primeiro não existir.

- [ ] **Step 1: Escrever `helpers_test.go`**

`newRoots(t) Roots` cria as pastas dentro de `filepath.EvalSymlinks(t.TempDir())`. `addApp(t, r, name, bundleID string, extra ...string) string` cria `<Apps[0]>/<name>.app/Contents/Info.plist` em XML com `CFBundleIdentifier`, mais trechos XML extras, e devolve o caminho. `put(t, path, size)` cria arquivo e pastas-mãe.

- [ ] **Step 2: Escrever os testes que falham**

```go
func TestDiscoverFindsAppsOneLevelDeep(t *testing.T)
// apps "Alfa" (com.x.alfa), "Sub/Beta" e "A/B/Funda": devolve só Alfa e Beta
func TestDiscoverSkipsSystemSelfAndLinks(t *testing.T)
// com.apple.Safari, com.take4.prune e um link simbólico .app ficam de fora: len == 0
func TestDiscoverReadsEmbeddedIdentifiers(t *testing.T)
// PlugIns/Share.appex com id com.x.alfa.share: slices.Contains(app.ids, "com.x.alfa.share")
func TestDiscoverKeepsAppWithBrokenInfoPlist(t *testing.T)
// Info.plist com "lixo": app presente, BundleID == "" e len(app.ids) == 0
func TestDiscoverFindsCask(t *testing.T)
// Caskroom/alfa/1.0/Alfa.app -> link para o app: app.Cask == "alfa"
```

- [ ] **Step 3: Rodar e ver falhar**

Run: `cd core && go test ./internal/apps/`
Expected: FAIL, `undefined: Discover`

- [ ] **Step 4: Implementar `apps.go` e `OwnedByUser`**

Ler plist com `plutil -extract <chave> raw -o - <arquivo>`. Identificadores embutidos: `Contents/PlugIns/*.appex`, `Contents/XPCServices/*.xpc`, `Contents/Library/LoginItems/*.app`, `Contents/Frameworks/*.app`. `helpers` vem das chaves de `SMPrivilegedExecutables`. `groups` vem de `codesign -d --entitlements - --xml`, lendo o array de `com.apple.security.application-groups`. `names` = nome do arquivo e `CFBundleName`. Processar os apps em paralelo, com até `runtime.NumCPU()` de cada vez. `NeedsPassword = !platform.OwnedByUser(path)`.

- [ ] **Step 5: Rodar os testes, `go vet` e compilar para os outros sistemas**

Run: `cd core && go vet ./... && go test ./internal/apps/ && GOOS=linux go build ./... && GOOS=windows go build ./...`
Expected: `ok` e nenhuma saída das compilações

- [ ] **Step 6: Commit** — `Lista os apps instalados`

---

### Task 3: Associar arquivos e achar sobras

**Files:**
- Create: `core/internal/apps/match.go`, `core/internal/apps/match_test.go`

**Interfaces:**
- Consumes: `Roots`, `App`, `Item`, `Plan`, `Discover`, `itemID`; `scanner.NotSafeNow(cfg, model.CleanupItem{Path: p})`, que sem categoria só confere a lista de ignorados.
- Produces:

```go
func List(r Roots, cfg model.Settings) []App // Discover + SizeBytes, do maior para o menor
func Inspect(r Roots, cfg model.Settings, appPath string) (Plan, error)
func Leftovers(r Roots, cfg model.Settings, now time.Time) Plan
func hasGit(dir string, timeout time.Duration) (found, finished bool)
func gitWarning(cfg model.Settings, path string) string // "" se não há git e a busca terminou
```

Regras fixas:

- Pastas de `Library`: `Application Support`, `Caches`, `Containers`, `Group Containers`, `Application Scripts`, `Preferences`, `HTTPStorages`, `WebKit`, `Saved Application State`, `Logs`, `LaunchAgents`.
- Sufixos descontados, sem diferenciar maiúsculas: `.plist`, `.binarycookies`, `.savedState`.
- Formato de identificador: `^[a-z][a-z0-9-]*(\.[a-z0-9_-]+){2,}$`, em minúsculas.
- Comparação por nome: minúsculas, só letras e números, com 3 caracteres ou mais.
- O que é exato de outro app instalado nunca é oferecido por nome.
- Ordem dos itens: app, exatos, por nome, serviços, informativos (os dois últimos só para mostrar). Dentro de cada grupo, do maior para o menor.
- Avisos (pt / en): por nome, `Associado só pelo nome. Confira antes.` / `Matched by name only. Check it first.`; git, `Contém repositório git.` / `Contains a git repository.`; git sem terminar, `Não deu para conferir se há repositório git.` / `Could not check for git repositories.`; serviço, `Serviço do sistema. Remova pelo Finder, que apaga em definitivo.` / `System service. Remove it in Finder, which deletes it permanently.`; sobra de fornecedor instalado, `Pode ser compartilhado com o <app>.` / `May be shared with <app>.`

- [ ] **Step 1: Escrever os testes que falham**

```go
func TestInspectSelectsOnlyExactMatches(t *testing.T)
// app "Orca", com.x.orca. Tabela caminho -> {Match, Selected}:
//   Application Support/com.x.orca           exact true
//   Preferences/com.x.orca.plist             exact true
//   HTTPStorages/com.x.orca.binarycookies    exact true
//   Containers/com.x.orca.share (appex)      exact true
//   Application Support/orca                 name  false
//   Application Support/me.y.orca            name  false
//   Preferences/com.x.orca.canary.plist      ausente
func TestInspectMatchesVendorFolder(t *testing.T)
// "Google Chrome": Application Support/Google/Chrome é name/false; Google e Google/DriveFS ausentes
func TestInspectIgnoresSharedIdentifiersAndGroups(t *testing.T)
// dois apps com appex org.sparkle.Updater e o mesmo grupo: nada disso aparece em nenhum dos dois
func TestInspectOffersDeclaredGroup(t *testing.T) // grupo só deste app: exact true
func TestInspectMatchesAgentByProgram(t *testing.T)
// LaunchAgents/qualquer.plist com ProgramArguments.0 dentro do .app: exact true; com /usr/bin/x: ausente
func TestInspectFindsServices(t *testing.T)
// SysLibrary/LaunchDaemons/a.plist com Program no .app, e PrivilegedHelperTools/com.x.h declarado:
// MatchService, Selected false, com aviso. Um terceiro, de outro app: ausente
func TestInspectNeverSelectsGitRepositories(t *testing.T)
// Application Support/com.x.orca/ws/.git: Selected false e Warning do git
func TestInspectHomeFoldersAreInfoOnly(t *testing.T) // ~/orca e ~/.orca: MatchInfo, Selected false
func TestInspectSkipsExcludedAndLinkedData(t *testing.T)
// caminho em ExcludePaths e pasta que é link simbólico: ausentes
func TestInspectMarksUnreadableFolder(t *testing.T) // chmod 000: Unreadable true
func TestInspectWithoutIdentifierOffersOnlyTheApp(t *testing.T)
// Info.plist quebrado, app "Zeta", Preferences/.plist e Application Support/com.x.outro: só MatchApp
func TestLeftoversRules(t *testing.T)
// now = hoje; idade 40 dias salvo indicação. Presentes, com Selected false:
//   Containers/com.sumiu.app (sem aviso); Containers/com.x.velho (aviso cita "Orca")
// Ausentes: com.x.orca, com.x.orca.helper, me.y.orca, group.com.apple.mail,
//   Caches/com.novo.app com 29 dias, LaunchAgents/com.sumiu.app.plist, "nod"
```

- [ ] **Step 2: Rodar e ver falhar**

Run: `cd core && go test ./internal/apps/ -run 'Inspect|Leftovers'`
Expected: FAIL, `undefined: Inspect`

- [ ] **Step 3: Implementar `match.go`**

`List` soma só o app e os itens exatos, com `DirSizeBounded` de 10 s por item, e não procura git. `Inspect` procura git por até 5 s por item. `MatchInfo` recebe tamanho e aviso de git, e nunca pode ser removido.

- [ ] **Step 4: Rodar os testes rápidos**

Expected: `ok`

- [ ] **Step 5: Comparar com o Mac real, só em leitura**

Escrever um teste temporário, não commitado, que chama `List` e `Inspect(DefaultRoots(), …)` para Conductor, Orca, ZapFast, OrbStack e AnyDesk. Expected: Conductor com cerca de 3,1 GB exatos; `orca` e `me.paolino.zapfast` por nome; o grupo `HUAQ24HBR6.dev.orbstack` exato; dois serviços do AnyDesk apontando para o app. `List` em até 60 s.

- [ ] **Step 6: Commit** — `Associa a cada app os arquivos que são dele`

---

### Task 4: Remover com segurança

**Files:**
- Create: `core/internal/apps/uninstall.go`, `core/internal/apps/finder.go`, `core/internal/apps/uninstall_test.go`
- Modify: `core/internal/model/types.go` (`CleanItemOutcome`), `core/internal/cleaner/cleaner.go` (`appendAuditLog`)

**Interfaces:**
- Consumes: tudo das Tarefas 2 e 3.
- Produces:

```go
// model.CleanItemOutcome ganha:
TrashedBytes int64 `json:"trashed_bytes,omitempty"` // na Lixeira; ainda não liberou espaço
// cleaner: appendAuditLog passa a ser AppendAuditLog(res model.CleanResult)

type System struct { // trocado por versões falsas nos testes
	Trash   func(path string) (dest string, err error)
	Running func(appPath string) bool
	Bootout func(plist string) error
}
func MacSystem() System
var ErrStalePlan error
// Uninstall não grava nada; devolve o resultado e os itens que falharam.
func Uninstall(r Roots, cfg model.Settings, sys System, plan Plan, pending []Item, ids []string, dryRun bool) (model.CleanResult, []Item, error)
func validate(r Roots, it Item) error
```

- [ ] **Step 1: Escrever os testes que falham**

O movedor falso usa `os.Rename` para uma pasta temporária e anota a ordem dos caminhos.

```go
func TestUninstallMovesAppBeforeData(t *testing.T)
// ordem anotada: .app, Application Support/...; Success nos dois
func TestMoveWithoutTrashPathIsFailure(t *testing.T)
// Trash devolve "" e nil, com o item ainda no lugar (senha cancelada): Success false
func TestReadOnlyParentIsRefused(t *testing.T)
// pasta-mãe com chmod 555: erro, e Trash nunca é chamado
func TestUninstallCountsTrashedNotReclaimed(t *testing.T)
// app de 1000 bytes: res.ReclaimedBytes == 0, Outcomes[0].TrashedBytes >= 1000, TrashedTo != ""
func TestAppFailureKeepsData(t *testing.T)
// Trash devolve erro no .app: um só resultado, com erro; dados no lugar; pendências vazias
func TestDataFailureContinuesAndBecomesPending(t *testing.T)
// falha no 1º de dois dados: o 2º sai; pendências == [1º], com AppName preenchido
func TestPendingItemCanBeRetried(t *testing.T) // Plan{} vazio + pendência: item movido
func TestRunningAppBlocksEverything(t *testing.T)
// Running true, com ids só de dados: erro, e Trash nunca é chamado
func TestStaleSelectionRemovesNothing(t *testing.T)
// um id conhecido e um desconhecido: errors.Is(err, ErrStalePlan), Trash nunca é chamado
func TestReplacedAppIsRefused(t *testing.T) // BundleID mudou depois do Inspect: erro, nada movido
func TestNewGitRepositoryIsRefused(t *testing.T) // .git criado depois do Inspect em item sem aviso
func TestExcludedAfterInspectIsRefused(t *testing.T)
func TestVanishedItemCountsAsRemoved(t *testing.T) // Success true, TrashedBytes 0
func TestAgentIsUnloadedBeforeMoving(t *testing.T) // Bootout chamado antes do Trash
func TestDryRunMovesNothing(t *testing.T)
func TestValidateRefusesPathsOutsideTheRules(t *testing.T)
// recusa: Apps[0]; Apps[0]/x.txt; Library; Library/Application Support; Library/Mail/x;
//   Library/Caches/a/b; Home/orca com MatchInfo; SysLibrary/LaunchDaemons/x.plist com MatchService; link simbólico;
//   Apps[0]/../Library/Caches/x
// aceita: Apps[0]/Sub/B.app; Application Support/Google/Chrome só com MatchName
func TestFinderCommandPassesPathAsArgument(t *testing.T)
// finderArgs(`/a/T3 "Ação" (Beta).app`): último argumento idêntico; o script não contém o caminho
```

- [ ] **Step 2: Rodar e ver falhar**

Run: `cd core && go test ./internal/apps/ -run 'Uninstall|App|Pending|Validate|Finder|Agent|DryRun|Stale|Item|Git|Exclu'`
Expected: FAIL, `undefined: Uninstall`

- [ ] **Step 3: Implementar `finder.go`**

`finderArgs(path string) []string` devolve `-e <script da Tarefa 1> <path>`, para `/usr/bin/osascript`, com limite de 10 minutos. Saída com erro `-2753` significa que o Finder não devolveu caminho: `MacSystem().Trash` devolve `"", nil`, e `Uninstall` responde `Não foi movido. A senha pode ter sido cancelada.` / `It was not moved. The password may have been cancelled.`, ou, se o item sumiu mesmo assim, `Saiu do lugar, mas não está na Lixeira.` / `It is gone, but not in the Trash.` Ignorar no stderr a linha `sandbox_extension_issue_file`. Traduzir também: `-1743`, `Libere o Take4Prune em Ajustes > Privacidade e Segurança > Automação > Finder.` / `Allow Take4Prune in Settings > Privacy & Security > Automation > Finder.` `Running` confere se algum caminho de `ps -axo comm=` começa com `<app>/`. `Bootout` roda `launchctl bootout gui/<uid> <plist>`, e erro de serviço não carregado é ignorado.

- [ ] **Step 4: Implementar `uninstall.go`**

Ordem: resolver ids, conferir app aberto, conferir identificador, depois para cada item validar, conferir ignorados e git, e mover. Medir o tamanho antes de mover. `Action` do resultado é `uninstall`.

- [ ] **Step 5: Rodar os testes rápidos**

Expected: `ok`

- [ ] **Step 6: Commit** — `Remove apps pelo Finder, com pendências para o que falhar`

---

### Task 5: Comandos da CLI

**Files:**
- Create: `core/cmd/take4prune/apps.go`, `core/internal/apps/store.go`, `core/internal/apps/store_test.go`
- Modify: `core/cmd/take4prune/main.go` (`switch` e `printUsage`), `README.md` (CLI Usage)

**Interfaces:**
- Consumes: `List`, `Inspect`, `Leftovers`, `Uninstall`, `MacSystem`, `cleaner.AppendAuditLog`.
- Produces:

```go
func SavePlan(p Plan) error          // ~/.take4prune/uninstall_plan.json, modo 0600
func LoadPlan() Plan
func SavePending(items []Item) error // ~/.take4prune/uninstall_pending.json, modo 0600
func LoadPending(cfg model.Settings) []Item // tira os que sumiram ou foram ignorados
```

| Comando | JSON |
|---|---|
| `apps --json` | `{"apps": [App], "pending": [Item]}` |
| `apps --app <caminho> --json` | `Plan`, já salvo |
| `leftovers --json` | `Plan` com `app` ausente, já salvo |
| `uninstall --ids a,b [--dry-run] --json` | `model.CleanResult` |

- [ ] **Step 1: Escrever os testes que falham**

```go
func TestPendingDropsVanishedAndExcluded(t *testing.T) // 3 salvos, 1 apagado, 1 ignorado: sobra 1
func TestPlanRoundTrip(t *testing.T)                   // SavePlan e LoadPlan preservam App e Items
func TestSafeCleanNeverSeesUninstallItems(t *testing.T)
// com plano e pendências salvos, cleaner.Execute(..., SafeOnly: true) sobre um relatório vazio:
// 0 resultados; e o JSON de last_scan não contém "uninstall"
```

Definir `HOME` com `t.Setenv("HOME", t.TempDir())`.

- [ ] **Step 2: Rodar e ver falhar** — Expected: `undefined: SavePlan`

- [ ] **Step 3: Implementar `store.go` e `apps.go`**

`uninstall`: as novas pendências são as antigas, menos as removidas, mais as que falharam. Fora do `--dry-run`, gravar pendências e histórico. Sem `--json`, imprimir uma linha por item, no estilo de `cmdClean`. Em pendências sem app no plano, a mensagem de app aberto não se aplica.

- [ ] **Step 4: Rodar a verificação completa**

Expected: todos os pacotes `ok`, código 0

- [ ] **Step 5: Conferir no Mac real, sem remover nada**

Run: `go run ./cmd/take4prune apps --app /Applications/Conductor.app --json`, depois `uninstall --dry-run --ids <um id exato> --json`
Expected: `dry_run: true`, e `ls` mostra o item no lugar

- [ ] **Step 6: Commit** — `Adiciona os comandos apps, leftovers e uninstall`

---

### Task 6: Estado e textos no app

**Files:**
- Create: `apps/macos/Sources/Take4Prune/PruneStore+Uninstall.swift`
- Modify: `Models.swift`, `EngineBridge.swift`, `Localization.swift`, `Views/HistoryView.swift`, `scripts/build-macos-app.sh`

**Interfaces:**
- Consumes: o JSON da Tarefa 5.
- Produces:

```swift
struct InstalledApp: Identifiable, Codable, Hashable // id = path; name, path, bundleID, sizeBytes, needsPassword, cask?
struct UninstallItem: Identifiable, Codable, Hashable // id, name, path, folder, match, sizeBytes, unreadable?, selected, needsPassword?, warning?, appName?
struct UninstallPlan: Codable { let app: InstalledApp?; let items: [UninstallItem] }
struct AppsReport: Codable { let apps: [InstalledApp]; let pending: [UninstallItem] }
// CleanItemOutcome: let trashedBytes: Int64?

// PruneStore, em EngineBridge.swift:
@Published var showingUninstall = false
@Published var appsReport: AppsReport?
@Published var uninstallPlan: UninstallPlan?   // nil: mostra a lista
@Published var uninstallSelection: Set<String> = []
@Published var isLoadingApps = false

// PruneStore+Uninstall.swift:
func loadApps() async
func openUninstall(_ app: InstalledApp) async
func openLeftovers() async
func uninstallSelected() async
func retryPending(_ item: UninstallItem) async
```

- [ ] **Step 1: Criar modelos, propriedades e textos**

`runEngine`, `decoder` e `refreshAfterClean` deixam de ser `private`. Textos em `L10n`, pt / en: `Desinstalar apps` / `Uninstall apps`; `Buscar app` / `Search apps`; `Sobras de apps removidos` / `Leftovers from removed apps`; `Pode conter dados de apps em uso. Confira cada item.` / `May include data from apps in use. Check each item.`; `Não será tocado` / `Will not be touched`; `Mostrar no Finder` / `Show in Finder`; `Pendências` / `Pending`; `Tentar de novo` / `Try again`; `Mover para a Lixeira` / `Move to Trash`; `sem acesso` / `no access`; `O <app> continua aberto. Feche-o e tente de novo.` / `<app> is still open. Quit it and try again.`; `<tamanho> na Lixeira. Esvazie-a para liberar o espaço.` / `<size> in the Trash. Empty it to free the space.`; `Instalado pelo Homebrew. Depois, rode: brew uninstall --cask <token>` / `Installed with Homebrew. Afterwards, run: brew uninstall --cask <token>`

- [ ] **Step 2: Implementar `uninstallSelected`**

Usar `isCleaning` como trava, igual a `cleanItems`. Se o app do plano estiver aberto, chamar `terminate()` nas instâncias de `NSWorkspace.shared.runningApplications` com o mesmo `bundleURL` e esperar até 10 s. Se continuar aberto, mostrar o erro e não chamar o motor. No fim, chamar `refreshAfterClean()` e `loadApps()`, e só então publicar a mensagem. Sucesso total volta para a lista.

- [ ] **Step 3: Histórico, permissão e Lixeira**

Em `trashPermissionHint`, acrescentar: `Para apps do administrador, esvazie pela Lixeira do Finder, que pede a senha.` / `For apps owned by the administrator, empty the Trash in Finder, which asks for the password.`

Em `HistoryView`, quando `reclaimedBytes == 0` e há `trashedBytes`, mostrar `<tamanho> na Lixeira`. No `Info.plist` gerado, adicionar `NSAppleEventsUsageDescription`: `Take4Prune uses Finder to move the items you choose to the Trash. / O Take4Prune usa o Finder para mover para a Lixeira os itens que você escolher.`

- [ ] **Step 4: Compilar**

Run: `cd apps/macos && swift build 2>&1 | tail -5`
Expected: `Build complete!`, sem avisos novos

- [ ] **Step 5: Commit** — `Liga o app ao desinstalador`

---

### Task 7: Telas

Dona: `write-swift`, com `apple-design:apple-design` para a revisão visual. O `uxlab` não se aplica: é para produtos web.

**Files:**
- Create: `apps/macos/Sources/Take4Prune/Views/UninstallView.swift`, `Views/UninstallDetailView.swift`
- Modify: `Views/MainPopoverView.swift` (navegação em `body` e cartão depois de `trashCard`)

**Interfaces:**
- Consumes: tudo da Tarefa 6; `Theme`, `PrimaryActionButton`, `Formatters.bytes`.
- Produces: `UninstallView(store:)`, `UninstallDetailView(store:plan:)`

- [ ] **Step 1: Cartão e lista**

O cartão segue o estilo de `CategoryRowCard`, com ícone `xmark.app`, sem tamanho. A lista tem voltar, busca por nome, ícone via `NSWorkspace.shared.icon(forFile:)`, tamanho e cadeado (`lock.fill`, com rótulo de acessibilidade) quando `needsPassword`. Pendências ficam no topo, só quando existem, com `Tentar de novo` e `Mostrar no Finder`. Sobras é a última linha. Estados: carregando e busca sem resultado.

- [ ] **Step 2: Detalhe**

Grupos nesta ordem: app e exatos, por nome, `Não será tocado` (serviços e `info`, com `Mostrar no Finder`). Cada linha mostra caixa de seleção, nome, `folder`, tamanho ou `sem acesso`, e o aviso em âmbar. Itens `info` e `service` não têm caixa. O rodapé mostra o total selecionado e o botão. A confirmação lista a quantidade, o tamanho e, se for o caso, que o app será fechado e que a senha será pedida. A mesma tela serve para as sobras, com o aviso no topo.

- [ ] **Step 3: Compilar e gerar o app**

Run: `make macos`
Expected: `==> Done!`

- [ ] **Step 4: Conferir as telas em português e inglês**

Abrir `dist/Take4Prune.app` e conferir lista, busca, Conductor, AnyDesk, sobras e um nome longo. Não remover nada neste passo.

- [ ] **Step 5: Commit** — `Adiciona as telas de desinstalar apps`

---

### Task 8: Prova de ponta a ponta

Com o usuário presente. Donas: `superpowers:verification-before-completion` e `superpowers:requesting-code-review`.

**Files:**
- Modify: `README.md` (seção curta sobre a função e as garantias)

- [ ] **Step 1: App descartável, com dados**

Criar `/Applications/T3P Teste (é).app`, com id `com.take4.prune.teste`, dados em `Application Support/com.take4.prune.teste` e em `Application Support/T3P Teste (é)`. Desinstalar pela tela. Expected: app e dados exatos na Lixeira; o associado por nome continua no lugar, porque veio desmarcado; histórico com 0 bytes liberados. Restaurar com "Colocar de Volta" e conferir com `ls`.

- [ ] **Step 2: Falha no meio**

Repetir com o item de dados protegido por `chflags uchg`. Se o Finder o mover mesmo assim, trocar o dono da pasta para root, com o usuário rodando o `sudo chown`, e cancelar a senha. Expected: o app sai, e o item vira pendência. Fechar e abrir o Take4Prune: a pendência continua. Rodar `chflags nouchg`, clicar em `Tentar de novo` e ver o item sair.

- [ ] **Step 3: App do root, pela tela**

Usar o Urban VPN Desktop, se o usuário ainda concordar. Expected: a janela pode fechar durante a senha, e o resultado aparece ao reabrir.

- [ ] **Step 4: Limpar só o que foi criado no teste**

Remover o app e os dados `com.take4.prune.teste`. Não esvaziar a Lixeira do usuário.

- [ ] **Step 5: README, verificação completa e `make cli-all`**

Expected: tudo `ok`, com os cinco binários gerados

- [ ] **Step 6: Commit** — `Documenta o desinstalador` — **e revisão final do branch**

Um único revisor novo, no modelo mais capaz, sobre o branch inteiro.

---

## Refinement ledger

| # | Achado | Tipo | Destino |
|---|---|---|---|
| 1 | "Pronto" não estava definido | gap | fixed: critério no desenho, provado na Tarefa 8 |
| 2 | Mover sem registrar o "Colocar de Volta" do Finder | gap | fixed: Finder, Tarefas 1 e 4 |
| 3 | A chamada nativa não pede senha | assumption | fixed: prova na Tarefa 1, com plano B |
| 4 | App removido e dados com falha ficam órfãos | gap | fixed: pendências, Tarefas 4, 5 e 7 |
| 5 | A janela pode fechar no pedido de senha | gap | fixed: estado no `PruneStore`, Tarefa 6 |
| 6 | Dados em subpasta de fornecedor escapam | gap | fixed: Tarefa 3 |
| 7 | Pasta sem permissão aparecia como 0 | gap | fixed: `Unreadable`, Tarefa 3 |
| 8 | O histórico contaria o espaço duas vezes | gap | fixed: `TrashedBytes`, Tarefas 4 e 6 |
| 9 | App trocado depois de aberto o detalhe | gap | fixed: Tarefa 4 |
| 10 | O Homebrew continua achando que o app existe | gap | accepted: a tela mostra o comando, Tarefa 6 |
| 11 | Usar as listas do Homebrew | route | dropped: a do Chrome leva os dados do Google Drive |
| 12 | Usar o Pearcleaner | route | dropped: associa arquivos de outros projetos e apps |
| 13 | Deixar de fora os apps do root | route | dropped: vira o plano B da Tarefa 1 |
| 14 | Reagir ao app arrastado para a Lixeira | route | dropped: não mostra antes quanto cada app ocupa |
| 15 | Dados exatos já marcados | assumption | accepted: escolha do usuário, Tarefa 3 |
| 16 | Serviços de `/Library`: o Finder os apaga em definitivo (provado na Tarefa 1) | assumption | fixed: só mostrados, Tarefas 3 e 7 |
| 17 | Sobras rendem pouco e podem errar | assumption | accepted: escolha do usuário, regra apertada na Tarefa 3 |
| 19 | App do root não sai com o "Esvaziar Lixeira" do Take4Prune | gap | fixed: a mensagem indica o Finder, Tarefa 6 |
| 18 | Permissões perdidas a cada versão | assumption | accepted: escolha do usuário, erro claro na Tarefa 4 |
