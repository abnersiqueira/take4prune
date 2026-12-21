# Desinstalar apps: desenho

Data: 2026-12-21 · Tamanho: projeto · Plataforma: macOS

## Intenção

O Take4Prune limpa os caches dos apps, mas não vê os dados que eles guardam em
`~/Library`. Arrastar um app para a Lixeira deixa esses dados para trás: no Mac do
usuário, o Conductor tem 0,6 GB de app e 3,1 GB de dados. O usuário pediu um
desinstalador **completo** dentro do Take4Prune. Ele não disse por que prefere isso ao
Pearcleaner, que já tem instalado.

## Objetivos

- Listar os apps instalados com o tamanho real (app + dados) e desinstalar um por vez.
- Mostrar cada caminho e tamanho antes de remover, com seleção por item.
- Funcionar no app e na CLI, com o mesmo motor, travas, Lixeira e histórico.

## Fora do escopo

- Remover arquivos de `/Library` (LaunchDaemons, LaunchAgents, PrivilegedHelperTools) ou
  extensões de sistema: só avisar e mostrar no Finder.
- Sobras de apps que já foram removidos (ver "Por que as sobras ficaram de fora").
- Linux e Windows: os comandos respondem que a função só existe no macOS.
- Senhas das Chaves (Keychain), desinstalação em lote e atualização do registro do Homebrew.

## O que faria disto um fracasso

- Apagar trabalho do usuário ou dados de um app que continua instalado.
- Qualquer item desta função entrar no "Limpar o seguro", na limpeza diária ou nos totais.

## Abordagens

1. **Mais uma categoria na varredura.** Menos trabalho, mas os apps inflariam o total "para
   revisar", e um app precisa de vários caminhos, enquanto cada item tem um só.
2. **Tela própria com o motor em Go por trás (escolhida pelo usuário).** Reaproveita travas,
   Lixeira, histórico e CLI. O Swift faz só o que exige o macOS: ícones, fechar o app e
   acionar o pedido de senha. Dá mais trabalho que a 1.
3. **Tudo em Swift.** Integração mais direta, mas duplica as travas e fica fora da CLI.

## Como funciona

### Lista de apps

Lê `/Applications` e `~/Applications`, com um nível de subpasta. Não usa o Spotlight, que
está desligado neste Mac. Ficam de fora apps com identificador `com.apple.*`, links
simbólicos e o próprio Take4Prune.

### O que pertence a um app

Busca só entradas diretas destas pastas de `~/Library`: Application Support, Caches,
Containers, Group Containers, Application Scripts, Preferences, HTTPStorages, WebKit,
Saved Application State, Logs e LaunchAgents.

| Associação | Regra | Seleção inicial |
|---|---|---|
| Exata | O nome é o identificador do app ou de uma extensão embutida, descontados sufixos como `.plist`, `.binarycookies` e `.savedState` | Marcada |
| Exata | Grupo declarado nos entitlements do app | Marcada |
| Exata | LaunchAgent do usuário cujo programa está dentro do `.app` | Marcada |
| Por nome | O nome, ou a última parte de um identificador, é igual ao nome do app (ex.: `orca`, `me.paolino.zapfast`) | Desmarcada, com aviso |
| Informativa | `~/<nome>` e `~/.<nome>` | Nunca oferecida para remoção |

- Identificador ou grupo que pertence a mais de um app instalado não associa nada. Exemplo
  real: 12 apps embutem `org.sparkle-project.Sparkle.Updater`.
- A regra por nome é necessária: o ZapFast tem o identificador `me.paolino.fastsapp`, mas guarda
  240 MB em `me.paolino.zapfast`.
- Prefixo nunca basta: `com.google.Chrome` não alcança `com.google.Chrome.canary`.
- Item com repositório git dentro vem desmarcado e com aviso, mesmo se a associação for
  exata. Se a busca por git não terminar, vale o mesmo.
- Caminhos na lista de ignorados do usuário não são oferecidos.
- `~/<nome>` fica de fora porque guarda código: `~/conductor` tem 6 repositórios e `~/orca`
  tem 10. `~/.<nome>` pode ser de outra ferramenta: `~/.claude` é do Claude Code, não só do
  Claude.app.

### Desinstalação

1. Abrir o detalhe de um app grava o plano em `~/.take4prune`, como já se faz com a última
   varredura. A remoção só aceita itens desse plano.
2. O app aberto é fechado de forma normal, após a confirmação. Se continuar aberto, nada é
   removido. O motor também confere isso, para valer na CLI.
3. O `.app` vai primeiro. Se ele falhar, os dados ficam intactos.
4. App do root: o Swift pede ao macOS que o mova para a Lixeira, e a senha é digitada no
   diálogo do sistema. Cancelar encerra tudo sem mexer nos dados. O motor confirma que o app
   saiu do lugar antes de seguir. Na CLI, esses apps são recusados com uma explicação.
5. LaunchAgent do usuário é descarregado antes de ir para a Lixeira.
6. Cada item é conferido de novo antes de mover: caminho, git e lista de ignorados.
7. Falha em um item de dados não interrompe os outros. O resultado diz o que ficou e por quê.
8. Tudo vai para a Lixeira e é registrado no `history.jsonl`. A mensagem final avisa que o
   espaço só é liberado ao esvaziá-la.

### Travas de caminho

`ValidateTargetPath` recusa `/Applications/X.app` por ser raso, e continua assim. A
desinstalação tem validação própria: o app precisa ser um `.app` dentro das pastas lidas
pela lista, e o dado precisa ser entrada direta das pastas de `~/Library` acima.

### Por que as sobras ficaram de fora

Foram testadas duas regras em 2026-12-21, só em leitura:

- **Identificador sem app instalado:** 51 itens, 252 MB. Mas 242 MB eram do ZapFast, que está
  instalado e usa outro identificador nos dados. O resto soma cerca de 10 MB.
- **A mesma regra, sem itens recentes, do mesmo fornecedor ou com nome de app instalado:**
  sobrou 1 item, o LaunchAgent do `ai-memory`, que está em uso.

Ou seja, a lista ofereceria dados de ferramentas em uso para liberar quase nada.

### Tela

A tela principal ganha um cartão "Desinstalar apps", que abre a lista com busca, ordenada por
tamanho. Usa `Theme` e os componentes atuais, em português e inglês.

```
‹ Desinstalar Conductor                 3,7 GB
 [x] Conductor.app                      0,6 GB
 [x] Dados   com.conductor.app          3,1 GB
 [x] Preferências, WebKit, cookies       24 MB
 ─ Não será tocado ─────────────────────────
  !  ~/conductor   2,2 GB, 6 repositórios git
                     [ Mover para a Lixeira ]
```

Serviços do app em `/Library` aparecem em "Não será tocado", com "Mostrar no Finder".
Estados: carregando, busca sem resultado, app aberto, senha cancelada e falha parcial.

### CLI

- `take4prune apps [--app <caminho>] [--json]`: lista os apps ou detalha um.
- `take4prune uninstall --ids <...> [--dry-run] [--json]`: remove itens do último plano.

## Riscos

- **Senha do sistema:** o motor não consegue mover apps do root (confirmado em 4 deles). O
  pedido de senha pelo macOS ainda não foi testado. É o primeiro passo do plano, com o
  usuário presente. Se não funcionar, o app será mostrado no Finder para remoção manual.
- **Permissões:** mover apps e containers pode exigir Acesso Total ao Disco ou Gerenciamento
  de Apps. Sem permissão, o item falha com uma mensagem que diz o que liberar.

## Testes

Testes em Go, com pastas temporárias, para: associação exata, por nome e compartilhada;
prefixo parecido; git dentro dos dados; validação de caminhos; app aberto; e falha do
app preservando os dados. Um teste garante que nada disto entra no "Limpar o seguro".
A tela é conferida no app compilado, com um app descartável.

## A cargo de quem constrói

Nomes de tipos e arquivos, cálculo de tamanhos em paralelo, textos finais e ícones.
