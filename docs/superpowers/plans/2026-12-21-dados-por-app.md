# Dados por app: plano de implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Mostrar do que são feitos os dados de cada app e apagar as partes escolhidas, com filtro de idade nas mídias.

**Architecture:** O pacote Go `core/internal/apps` ganha `data.go`, que percorre os dados já associados ao app e os divide em linhas, e `data_remove.go`, que as reconfere e apaga. A CLI expõe os dois em JSON. No Swift, abrir um app mostra as abas Dados e Desinstalar.

**Tech Stack:** Go 1.24 sem dependências, SwiftUI (macOS 14+).

**Spec:** `docs/superpowers/specs/2026-12-21-dados-por-app-design.md`

## Global Constraints

- Nenhuma dependência nova. `make cli-all` continua compilando para macOS, Linux e Windows.
- Fora do macOS, os comandos saem com código 1 e `only available on macOS`.
- Nada vem marcado. Nada daqui entra em `RunFullScan`, "Limpar o seguro", limpeza diária ou totais da varredura.
- Cortes: 100 MB por linha, 10 MB para a pasta de cima, 80% para pasta de mídia. MB decimal, como `Formatters.bytes`.
- Tamanhos sempre por `platform.FileUsage`.
- `use_trash` desligado apaga em definitivo; ligado, usa a Lixeira.
- O histórico nunca recebe nomes de arquivos de mídia.
- Textos em português e inglês: `cfg.Tr(pt, en)` no Go, `L10n` no Swift.
- Testes só em pastas temporárias, com `newRoots` e `fakeMac`.
- Commits em português, só com a autoria do usuário.
- Compilar o app com `make macos`; `swift build` falha neste Mac.

**Verificação completa** (tarefas 4 e 6), em processos simultâneos:

```bash
cd core && go build ./... && go vet ./... || exit 1
go test ./internal/apps/ ./internal/scanner/ & a=$!
go test ./internal/cleaner/ -run 'Worktree|Removal' & b=$!
go test ./internal/cleaner/ -skip 'Worktree|Removal' & c=$!
r=0; for p in $a $b $c; do wait $p || r=1; done; exit $r
```

## Review Focus

1. Biblioteca `.photoslibrary` ou pasta com git cheia de fotos: nunca vira mídia, só uma linha inteira com aviso. (Tarefa 2)
2. `VIDEO.MP4` em maiúsculas conta como vídeo; arquivo sem extensão conta como "Outros". (Tarefa 2)
3. App sem dados, ou só com arquivos minúsculos: tela com "Outros" e nenhuma linha, sem erro. (Tarefa 2)
4. App removido, trocado ou com dados que deixaram de ser dele entre a tela e o clique: recusa tudo. (Tarefa 3)
5. Pasta de mídia trocada por um link simbólico depois da tela: nada fora dela é tocado. (Tarefa 3)

## Arquivos

| Arquivo | Papel |
|---|---|
| `core/internal/apps/data.go` (novo) | Tipos, divisão em linhas, `InspectData` |
| `core/internal/apps/data_remove.go` (novo) | `ParsePicks`, `RemoveData` |
| `core/internal/apps/{match,apps,store,uninstall}.go` | `related`, total com itens pelo nome, registro da tela, `exited` |
| `core/internal/platform/platform_{darwin,linux,windows}.go` | `FileChanged` |
| `core/cmd/take4prune/{apps,main}.go` | `apps --data` e `data` |
| `apps/macos/.../PruneStore+AppData.swift` (novo) | Carregar e apagar |
| `apps/macos/.../Views/AppDetailView.swift` (novo) | Barra do topo e abas |
| `apps/macos/.../Views/AppDataView.swift` (novo) | Aba Dados |

---

### Task 1: Total real na lista

**Files:** Modify `core/internal/apps/match.go`, `core/internal/apps/apps.go`. Test `core/internal/apps/match_test.go`.

**Interfaces:**
- Produces: `func related(r Roots, cfg model.Settings, m matcher, app App) []Item`: entradas exatas, por nome e `Fornecedor/App`, com `Path`, `Folder` e `Match`, sem as ignoradas. `App.ByName bool` (`json:"by_name,omitempty"`).

- [x] **Step 1: Teste que falha.** `TestListCountsWhatOnlyMatchesByName`: app "Google Chrome" (`com.google.Chrome`) com 1000 bytes em `Application Support/Google/Chrome` e app "Orca" só com dados exatos.

```go
if chrome.SizeBytes < 1000 || !chrome.ByName { t.Fatalf("%+v", chrome) }
if orca.ByName { t.Fatal("orca has only exact data") }
```

  No mesmo teste, `Inspect` do Chrome: `plan.App.SizeBytes == chrome.SizeBytes`, e o item por nome continua com `Selected == false`.
- [x] **Step 2:** `cd core && go test ./internal/apps/ -run ListCounts`. Esperado: FAIL (não compila, falta `ByName`).
- [x] **Step 3:** Extrair `related` de `Inspect` e usá-la em `List` e `Inspect`. `SizeBytes` soma app, exatos e por nome nos dois; `ByName` é verdadeiro quando algum item por nome entrou. Ajustar o comentário do campo `SizeBytes` e testes antigos que esperem o total sem os itens por nome.
- [x] **Step 4:** `go test ./internal/apps/`. Esperado: `ok`.
- [x] **Step 5:** Commit "Soma na lista de apps o que só bate pelo nome".

### Task 2: Dividir os dados em linhas

**Files:** Create `core/internal/apps/data.go`, `core/internal/apps/data_test.go`. Modify `platform_{darwin,linux,windows}.go`, `store.go`, `helpers_test.go`.

**Interfaces:**
- Consumes: `related` (Task 1).
- Produces:

```go
type RowKind string // "video", "photo", "audio", "document", "folder", "file"
type Amount struct { Files int `json:"files"`; SizeBytes int64 `json:"size_bytes"` }
type DataRow struct {
	ID string `json:"id"`; Kind RowKind `json:"kind"`; Name string `json:"name"`
	Path string `json:"path,omitempty"` // empty for media
	Amount
	Older map[int]Amount `json:"older,omitempty"` // media only: 30, 90, 365
	Warning string `json:"warning,omitempty"`; Unreadable bool `json:"unreadable,omitempty"`
}
type DataView struct {
	App App `json:"app"`; Rows []DataRow `json:"rows"`
	OtherBytes int64 `json:"other_bytes"`
	MediaFolders []string `json:"media_folders"`; TakenAt time.Time `json:"taken_at"`
}
func (k RowKind) media() bool
func mediaKind(name string) RowKind // "" when it is not media
func fileAge(info os.FileInfo, now time.Time) time.Duration
func InspectData(r Roots, cfg model.Settings, appPath string, now time.Time) (DataView, error)
func SaveData(v DataView) error // ~/.take4prune/app_data.json
func LoadData() DataView
// platform: the newest of mtime and ctime. The creation date moves back when an app copies an old mtime.
func FileChanged(info os.FileInfo) time.Time
```

  Cortes como variáveis `bigRow = 100_000_000`, `topRow = 10_000_000`; o `TestMain` usa 1000 e 100.

- [x] **Step 1: Testes que falham.** Um ajudante `rowsOf(t, files map[string]int) DataView` cria o app "Orca" e arquivos relativos a `~/Library`. Todos conferem `soma(Rows) + OtherBytes == total dos arquivos`.

| Teste | Entrada, em `Group Containers/com.x.orca` salvo indicação | Esperado |
|---|---|---|
| `TestWhatsAppLikeContainer` | `Message/Media/a/b/v.mp4` 5000, `.../f.jpg` 2000, `ChatStorage.sqlite` 1500 + `-wal` 100, `x.json` 50 | linhas `video` 5000, `photo` 2000, `file` 1600 com aviso de banco; Outros 50; `MediaFolders` = `Message` |
| `TestImagesOfAProgramAreNotMedia` | `Extensions/e/icon.png` 400, `Extensions/e/app.js` 3000 | uma linha `folder` "Extensões"; nenhuma `photo` |
| `TestPackagesAndRepositoriesAreNotMedia` | `L.photoslibrary/a.jpg` 3000; `repo/.git/HEAD` 1 + `repo/b.jpg` 3000 | duas linhas `folder`; a segunda com aviso de git |
| `TestDescendsToTheBigFolder` | `A/B/big.bin` 2000, `A/small` 10 | linha `file` de `A/B/big.bin`; Outros 10 |
| `TestKnownFolderStopsTheDescent` | `OptGuideOnDeviceModel/2025/weights.bin` 4000 | linha `folder` "Modelo de IA do Chrome" (pt) / "Chrome AI model" (en) |
| `TestTopFolder` | `Caches/com.x.orca/a` 500; `Logs/com.x.orca/a` 50; `Preferences/com.x.orca.plist` 500 | só Caches vira linha; Outros 550 |
| `TestUpperCaseAndNoExtension` | `m/VIDEO.MP4` 5000, `m/semextensao` 200 | `video` 5000; Outros 200 |
| `TestAppWithoutData` | nenhum arquivo | `Rows` vazia e não nula, Outros 0, sem erro |
| `TestUnreadableFolder` | pasta `0o000` | linha com `Unreadable` |

  `TestAgesUseTheNewestDate`: vídeo com `Chtimes` de 400 dias atrás, criado agora: `Older[30].Files == 0`. `now` avançado em 100 dias no `InspectData` faz o mesmo vídeo contar em 30 e 90, não em 365. `TestFileAge`, com um `os.FileInfo` falso sem `Stat_t`: 100 dias atrás dá 100 dias; data futura dá 0.
- [x] **Step 2:** `go test ./internal/apps/ -run 'WhatsApp|Program|Packages|Descends|Known|TopFolder|UpperCase|WithoutData|Unreadable|Age'`. Esperado: FAIL ao compilar.
- [x] **Step 3:** `FileChanged`: no macOS, o maior entre `ModTime` e `Ctimespec`; nos outros, `ModTime`. `fileAge` parte dele.
- [x] **Step 4:** `InspectData`. Percorre cada item de `related` uma vez, montando a árvore com tamanho, tamanho por tipo, git e arquivos grandes; links simbólicos são pulados. Depois divide:

```text
split(node, top):
  node.size < bigRow e não top            -> Outros
  nome conhecido                          -> linha folder
  não top, sem git, sem pacote dentro, mídia >= 80% -> MediaFolders; não mídia >= bigRow vira linha file; resto Outros
  é pacote                                -> linha folder
  tem filha ou arquivo não mídia >= bigRow -> split(filhas); arquivos grandes viram linha file; resto Outros
  top                                     -> linha folder se >= topRow e a pasta não é Preferences/LaunchAgents; senão Outros
  senão                                   -> linha folder
```

  Um arquivo de mídia grande solto fora de pasta de mídia também vira linha `file`. Tipos: vídeo `mp4 mov m4v mkv webm avi 3gp`; foto `jpg jpeg png heic webp gif tiff`; áudio `opus ogg mp3 m4a aac wav caf amr`; documento `pdf doc docx xls xlsx ppt pptx zip rar`. Banco: `sqlite sqlite3 db sqlitedb`, levando `-wal`, `-shm` e `-journal`. Pacotes: `photoslibrary app bundle framework fcpbundle logicx band`. Nomes conhecidos (pt/en): `OptGuideOnDeviceModel` Modelo de IA do Chrome / Chrome AI model; `Service Worker` Dados offline de sites / Offline site data; `IndexedDB` Bancos de dados de sites / Site databases; `Cache`, `Code Cache` e `GPUCache` Cache; `Extensions` Extensões / Extensions. Outras linhas usam o caminho relativo à pasta de cima. `IndexedDB` recebe o aviso de banco. Avisos se acumulam com espaço, como em `measure`: só pelo nome, git, banco ("Banco de dados: pode conter conversas ou contas." / "Database: may contain conversations or accounts."), disco virtual ("Disco virtual: contém suas máquinas e arquivos." / "Virtual disk: holds your machines and files."). Mídias primeiro, por tamanho; depois as outras, por tamanho. IDs por `itemID`: `kind + ":" + app.Path` nas mídias, o caminho nas outras.
- [x] **Step 5:** `go test ./internal/apps/`. Esperado: `ok`.
- [x] **Step 6:** Commit "Divide os dados de um app em linhas".

### Task 3: Apagar as linhas escolhidas

**Files:** Create `core/internal/apps/data_remove.go`, `core/internal/apps/data_remove_test.go`. Modify `uninstall.go`, `core/internal/model/types.go`.

**Interfaces:**
- Consumes: `DataView`, `mediaKind`, `fileAge`, `related`, `System`, `inside`, `ErrStalePlan`.
- Produces: `CleanItemOutcome.Files int` (`json:"files,omitempty"`), `func exited(sys System, appPath string) bool` (espera extraída de `closed`), e:

```go
type Pick struct { ID string; OlderThan int } // days; 0 for everything
func ParsePicks(s string) ([]Pick, error)     // "app_a@90,app_b"
func RemoveData(r Roots, cfg model.Settings, sys System, view DataView, picks []Pick, now time.Time, dryRun bool) (model.CleanResult, error)
```

- [x] **Step 1: Testes que falham**, sobre a árvore do `TestWhatsAppLikeContainer`:

| Teste | Confere |
|---|---|
| `TestParsePicks` | `"a@90,b"` dá `{a 90},{b 0}`; `"a@"`, `"a@-1"`, `"a@x"` e `""` dão erro |
| `TestRemovesOnlyTheChosenKind` | escolher `video`: some só `v.mp4`; pastas de mídia, foto e banco ficam; `ReclaimedBytes >= 5000`, `Files == 1`, `Path == ""` no resultado |
| `TestAgeLimitKeepsRecentFiles` | `video@90` com `now` e `TakenAt` 100 dias à frente e um segundo vídeo com `Chtimes` em `now`: só o antigo sai |
| `TestFilesNewerThanTheScreenStay` | vídeo criado após `TakenAt`, com `Chtimes` antigo, fica com `OlderThan` 0 |
| `TestDatabaseLeavesWithItsFiles` | escolher a linha do banco remove `ChatStorage.sqlite` e `-wal` |
| `TestAgeOnAFolderIsRefused` | `id-da-pasta@30` dá erro e nada muda |
| `TestDataOfAnOpenAppStays` | `running` verdadeiro: erro "is still open", nada muda, nenhum `bootout` |
| `TestDataChangedSinceTheScreen` | app removido, `bundleID` trocado ou ID desconhecido: `ErrStalePlan`; caminho adulterado para fora, item ignorado ou git novo: a linha falha e nada muda |
| `TestMediaFolderSwappedForALink` | pasta trocada por link para outra com `.mp4`: arquivo de fora intacto |
| `TestOneFailureDoesNotStopTheRest` | subpasta `0o555`: a outra sai, `Success` falso, `RemainingCount == 1`, `ReclaimedBytes > 0` |
| `TestMediaGoesToOneTrashFolder` | `use_trash`: uma entrada só em `platform.TrashDir()`, com subpastas mantidas, `TrashedBytes >= 5000` e `ReclaimedBytes == 0` |
| `TestDataDryRunChangesNothing` | `dryRun`: números iguais, disco igual |

- [x] **Step 2:** `go test ./internal/apps/ -run 'Picks|Chosen|AgeLimit|Newer|Database|AgeOn|OpenApp|Changed|Swapped|OneFailure|OneTrash|DataDryRun'`. Esperado: FAIL ao compilar.
- [x] **Step 3:** `RemoveData`: valida picks, app e fechamento antes de tocar em algo. Cada linha gera um resultado com `Action: "app_data"`. Caminho aceito só se for igual ou estiver dentro de um item atual de `related`, sem link no meio (`inside`), sem ser ignorado e sem git que a linha não avisava.
  - Mídia: percorre `view.MediaFolders`, mantém `mediaKind(nome) == Kind`, `fileAge >= OlderThan` e `FileChanged` até `TakenAt`, e não entra em links, pacotes ou pastas com git. Apaga por `os.OpenRoot(pasta)` e `Root.Remove(rel)`, para um link trocado no caminho não desviar. Arquivo que já sumiu não é falha.
  - Lixeira: mídias vão por `os.Rename` para `TrashDir()/<App> · <Tipo> <2006-01-02 150405>/<caminho relativo a ~/Library>`; as outras linhas usam `sys.Trash` e a trava `platform.CanWrite` da pasta-mãe.
  - Pasta ou arquivo sem Lixeira: `os.RemoveAll`, com a mensagem de permissão de `erase`; extrair essa mensagem para uma função comum.
  - Falha de mídia: "N arquivo(s) não saíram: <motivo do primeiro>" / "N file(s) stayed: …", sem o nome do arquivo.
- [x] **Step 4:** `go test ./internal/apps/`. Esperado: `ok`.
- [x] **Step 5:** Commit "Apaga as partes escolhidas dos dados de um app".

### Task 4: CLI

**Files:** Modify `core/cmd/take4prune/apps.go`, `main.go`, `README.md`. Test `core/internal/cleaner/cleaner_test.go` (perto de `TestSafeCleanNeverSeesUninstallItems`).

**Interfaces:**
- Produces: `apps --app <caminho> --data [--json]` grava e imprime `DataView`; `data --ids <id[@dias],...> [--dry-run] [--json]` imprime `CleanResult`.

- [x] **Step 1:** Teste `TestSafeCleanNeverSeesAppData`: `SaveData` com uma linha, `Execute` com `SafeOnly` sobre um relatório vazio: nenhum resultado e o arquivo da linha continua lá.
- [x] **Step 2:** `cmdData`, seguindo `cmdUninstall`: `requireMac`, `fail`, mensagem de `ErrStalePlan`, `AppendAuditLog` quando não é `dry-run`. Sem `--json`, `--data` imprime uma linha por item e "Outros". `--data` sem `--app` falha com `--data needs --app`. Incluir os dois na ajuda e no README.
- [x] **Step 3:** Verificação completa. Esperado: tudo `ok`, código 0. Depois `GOOS=linux go vet ./...` e `GOOS=windows go vet ./...`, sem saída.
- [x] **Step 4:** Só leitura, em dados reais: `./build/take4prune apps --app "/Applications/Google Chrome.app" --data` mostra "Modelo de IA do Chrome" com mais de 4 GB; repetir com o Spark, que precisa ter mais de uma linha. Se não tiver, parar e rever a regra 3.
- [x] **Step 5:** Commit "Expõe os dados por app na CLI".

### Task 5: Telas

**Files:** Create `PruneStore+AppData.swift`, `Views/AppDetailView.swift`, `Views/AppDataView.swift`. Modify `Models.swift`, `EngineBridge.swift`, `Localization.swift`, `PruneStore+Uninstall.swift`, `Views/{MainPopoverView,UninstallView,UninstallDetailView,HistoryView}.swift`.

**Interfaces:**
- Consumes: o JSON da Task 4.
- Produces: `struct Amount`, `DataRow` (`older: [String: Amount]?`), `AppDataReport`; `InstalledApp.byName: Bool?`; em `PruneStore`: `openedApp: InstalledApp?`, `appData: AppDataReport?`, `dataSelection: Set<String>`, `dataAge: Int` (0, 30, 90, 365), `openApp(_:)`, `loadAppData()`, `removeSelectedData()`.

- [x] **Step 1:** Modelos e `PruneStore+AppData.swift`. `openApp` zera seleção e idade e carrega os dados. `removeSelectedData` fecha o app com o `quit` atual (tirar o `private`), manda `id@dias` nas mídias quando `dataAge > 0`, recarrega dados e lista e mostra o resultado como em `uninstall`.
- [x] **Step 2:** `AppDetailView`: `UninstallTopBar` e um `Picker` segmentado Dados/Desinstalar, com Dados inicial. A aba Desinstalar chama `openUninstall` ao ser aberta. `UninstallDetailView` só desenha a própria barra quando `plan.app == nil`, o caso das sobras. Desinstalar com sucesso também limpa `openedApp`.
- [x] **Step 3:** `AppDataView`, conforme o esboço do desenho: seções "Mídias" (com o filtro) e "Pastas e arquivos grandes", "Outros" sem caixa de seleção, `StatusPill`, barra de ação. Contagem e tamanho das mídias vêm de `older[dataAge]`; mídia com 0 arquivos no filtro fica desabilitada. Linha sem acesso fica desabilitada e indica o Acesso Total ao Disco. Vazio: "Este app não guarda dados relevantes." / "This app stores no significant data."
- [x] **Step 4:** Confirmação. Título: "Apagar <tamanho> de dados do <app>?". Mensagem, na ordem: o app será fechado; com mídia, "O app pode não conseguir baixar essas mídias de novo."; com aviso de banco, "Inclui banco de dados: conversas ou contas podem ser perdidas."; por fim `cannotBeUndone` ou o texto da Lixeira.
- [x] **Step 5:** Lista: o cartão e o título passam a "Apps" / "Apps", com subtítulo "Veja os dados de cada app ou desinstale" / "See each app's data or uninstall it". `byName` mostra "inclui itens pelo nome" / "includes matches by name" sob o nome. Histórico: nome da linha com a contagem quando houver `files`.
- [x] **Step 6:** `make macos`. Esperado: `Done!`, sem erros.
- [x] **Step 7:** Conferir por imagem, com motor só de leitura, em pt e en: lista, Chrome, OrbStack, app sem dados e um relatório falso no formato do WhatsApp, com o filtro em 90 dias.
- [x] **Step 8:** Commit "Adiciona a aba Dados aos apps".

### Task 6: Prova real e entrega

- [x] **Step 1:** Criar um app descartável em sandbox, com vídeos e fotos falsos no container, parte com `touch -t` de um ano atrás. O `ctime` não pode ser recuado, então o corte por idade só é provado nos testes da Task 3; aqui se prova que ele não apaga nada recente.
- [x] **Step 2:** Com a CLI compilada, `--dry-run` e depois `video@90`: nada sai, nem os com data antiga. Em seguida `video`: conferir com listagem antes e depois que só os vídeos saíram e que a Lixeira não mudou. Repetir com `use_trash` ligado em um `HOME` temporário, sem mexer no ajuste do usuário.
- [x] **Step 3:** Desinstalar o app descartável e conferir que nada dele ficou.
- [x] **Step 4:** Verificação completa, `make macos` e `make cli-all`.
- [x] **Step 5:** Revisão final do branch por um único subagente (`code-reviewer.md`), corrigir os achados e rodar de novo a verificação completa.
- [x] **Step 6:** Perguntar ao usuário sobre reinstalar em `/Applications` e abrir o PR. O PR diz que o WhatsApp real não foi testado.
