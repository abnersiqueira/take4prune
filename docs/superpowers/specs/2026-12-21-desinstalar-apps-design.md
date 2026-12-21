# Desinstalar apps: desenho

Data: 2026-12-21 · Tamanho: projeto · Plataforma: macOS

## Mudança de 2026-12-21: apagar direto por padrão

Depois de usar a primeira versão, o usuário pediu que o Take4Prune **inteiro** apague direto, com
a Lixeira como opção nos Ajustes (`use_trash`, desligada). O resto deste documento descreve o
modo Lixeira; no padrão, muda o seguinte:

- **O que vale para tudo:** itens de revisão, worktrees e apps são apagados na hora, sem volta. A
  confirmação diz isso. "Limpar o seguro" e a limpeza diária não mudam.
- **Worktrees:** o `.patch` continua obrigatório antes de remover alterações, e agora é gravado
  em disco (`fsync`) antes de apagar. Arquivos ignorados pelo git, como `.env`, não entram nele,
  e a tela avisa. Os metadados do worktree ficam no repositório: guardam os commits de um
  `HEAD` solto.
- **Apps do root:** o macOS pede a senha e o `.app` é apagado como administrador. Isso só vale para
  o próprio app, já validado, nunca para dados ou serviços de `/Library`. O comando recebe o
  caminho como argumento, entra na pasta e confere onde está antes de apagar, para que uma
  pasta trocada por link durante o pedido de senha não desvie a remoção.
- **Senha cancelada:** o motor descobre se precisa da senha antes de apagar qualquer coisa, então o app
  fica inteiro e os dados também.
- **Espaço:** conta como liberado na hora. Falha parcial soma só o que saiu.
- **Containers:** exigem Acesso Total ao Disco, como antes.

## Intenção

O Take4Prune limpa os caches dos apps, mas não vê os dados que eles guardam em
`~/Library`. Arrastar um app para a Lixeira deixa esses dados para trás: no Mac do
usuário, o Conductor tem 0,6 GB de app e 3,1 GB de dados. O usuário pediu um
desinstalador **completo** dentro do Take4Prune. Ele não disse por que prefere isso ao
Pearcleaner, que já tem instalado. O argumento mais forte é a precisão: na configuração atual,
o Pearcleaner lista para o Claude o `~/.claude` e arquivos `CLAUDE.md` de outros projetos.

**Pronto quando:** um app descartável e um app do root são removidos com seus dados, nada fora
do que foi marcado muda de lugar, e tudo pode ser restaurado da Lixeira.

## Objetivos

- Listar os apps instalados com o tamanho real (app + dados) e desinstalar um por vez.
- Mostrar cada caminho e tamanho antes de remover, com seleção por item.
- Avisar quais serviços o app deixou em `/Library` e mostrá-los no Finder.
- Listar sobras de apps que já foram removidos, só para revisão.
- Funcionar no app e na CLI, com o mesmo motor, travas, Lixeira e histórico.

## Fora do escopo

- Remover serviços de `/Library` e extensões de sistema (ver Riscos).
- Botão "Desfazer" próprio: a restauração usa o "Colocar de Volta" do Finder.
- Certificado de assinatura fixa.
- Linux e Windows: os comandos respondem que a função só existe no macOS.
- Senhas das Chaves (Keychain), desinstalação em lote e atualização do registro do Homebrew. Para
  app instalado por ele, a tela mostra o comando `brew uninstall --cask`.

## O que faria disto um fracasso

- Apagar trabalho do usuário ou dados de um app que continua instalado.
- Qualquer item desta função entrar no "Limpar o seguro", na limpeza diária ou nos totais.

## Abordagens

1. **Mais uma categoria na varredura.** Menos trabalho, mas os apps inflariam o total "para
   revisar", e um app precisa de vários caminhos, enquanto cada item tem um só.
2. **Tela própria com o motor em Go por trás (escolhida pelo usuário).** Reaproveita travas,
   Lixeira, histórico e CLI. O Swift cuida dos ícones e de fechar o app. O motor pede ao
   Finder que mova os itens, e o próprio macOS pede a senha quando precisa. Dá mais trabalho que a 1.
3. **Tudo em Swift.** Integração mais direta, mas duplica as travas e fica fora da CLI.

Rotas avaliadas depois e descartadas: usar o Pearcleaner (imprecisão acima); usar as listas do
Homebrew, que cobrem 29 dos 49 apps (a do Chrome leva a pasta `Google`, com 919 MB do Google
Drive); e reagir quando o usuário arrasta um app para a Lixeira (não mostra antes quanto cada
app ocupa).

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
| Por nome | Pasta `<Fornecedor>/<App>` que forma o nome do app (ex.: `Google/Chrome`) | Desmarcada, com aviso |
| Serviço | Arquivo em `/Library/LaunchDaemons` ou `/Library/LaunchAgents` cujo programa está dentro do `.app`, ou serviço declarado em `SMPrivilegedExecutables`, com o binário de mesmo nome em `/Library/PrivilegedHelperTools` | Nunca oferecida para remoção, com "Mostrar no Finder" |
| Informativa | `~/<nome>` e `~/.<nome>` | Nunca oferecida para remoção |

- Identificador ou grupo que pertence a mais de um app instalado não associa nada. Exemplo
  real: 12 apps embutem `org.sparkle-project.Sparkle.Updater`.
- A regra por nome é necessária: o ZapFast tem o identificador `me.paolino.fastsapp`, mas guarda
  240 MB em `me.paolino.zapfast`.
- Prefixo nunca basta: `com.google.Chrome` não alcança `com.google.Chrome.canary`.
- Item com repositório git dentro vem desmarcado e com aviso, mesmo se a associação for
  exata. Se a busca por git não terminar, vale o mesmo.
- Pasta que o macOS não deixa ler, como a do Chrome sem permissão, mostra "sem acesso", nunca 0.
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
4. O motor pede ao Finder que mova cada item, com o caminho passado como argumento, nunca
   montado dentro do script. Assim funciona o "Colocar de Volta", e o macOS pede a senha para
   itens do root. Cancelar a senha do app encerra tudo sem mexer nos dados.
   Cancelar não gera erro próprio: um item só conta como movido quando saiu do lugar **e** o
   Finder devolveu o caminho na Lixeira.
5. LaunchAgent do usuário é descarregado antes de ir para a Lixeira.
6. Cada item é conferido de novo antes de mover: caminho, identificador do app, git e lista de
   ignorados. Item que já não existe conta como removido, com 0 bytes.
7. Falha em um item não interrompe os outros. O que falhou fica salvo como pendência, visível
   na tela com "Tentar de novo", porque o app já não aparece na lista para se chegar a ele.
8. O progresso fica no `PruneStore`, não na tela: a janela da barra de menus pode fechar
   quando o pedido de senha aparecer.
9. O resultado vai para o `history.jsonl` com o caminho na Lixeira e 0 bytes liberados. A
   mensagem diz quanto está na Lixeira. O espaço só é somado ao esvaziá-la, para não contar
   duas vezes.

### Travas de caminho

`ValidateTargetPath` recusa `/Applications/X.app` por ser raso, e continua assim. A
desinstalação tem validação própria: o app precisa ser um `.app` dentro das pastas lidas
pela lista, e o dado, uma entrada das pastas de `~/Library` acima. Links simbólicos são
recusados. Também é recusado qualquer item cuja pasta o usuário não pode gravar, porque ali o
Finder apaga em definitivo em vez de mover para a Lixeira.

### Sobras

Lista separada dentro da mesma tela, com nada marcado e aviso de que pode errar. Entra o que
tem nome no formato de identificador (`com.empresa.app`) nas pastas de dados. Ficam de fora:

- o que pertence a app instalado, extensão embutida ou ao sistema;
- o que tem, em qualquer parte do identificador, o nome de um app instalado (caso do ZapFast);
- o que foi alterado nos últimos 30 dias;
- LaunchAgents (caso do `ai-memory`, que está em uso);
- nomes simples, como `nod`, porque não há como saber o dono.

Item de um fornecedor que ainda tem app instalado ganha um aviso, porque pode ser
compartilhado. No teste de 2026-12-21 a regra achou 31 itens e 5 MB (Word, Outlook, Teams,
Calendars), todos com esse aviso. O usuário quis a lista mesmo com esse ganho pequeno.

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
Estados: carregando, busca sem resultado, app aberto, senha cancelada, falha
parcial e pendências.

### CLI

- `take4prune apps [--app <caminho>] [--json]`: lista os apps ou detalha um.
- `take4prune leftovers [--json]`: lista as sobras.
- `take4prune uninstall --ids <...> [--dry-run] [--json]`: remove itens do último plano.

## Riscos

- **Senha pelo Finder (testado em 2026-12-21):** o Urban VPN Desktop, que é do root, foi para a
  Lixeira com a senha e voltou com "Colocar de Volta". Cancelar a senha não mudou nada.
- **Serviços de `/Library` (testado):** o Finder apagou um arquivo de teste em definitivo, sem
  avisar. Por isso o usuário decidiu que os serviços são só mostrados.
- **Containers de outros apps (testado):** nem o Finder pode movê-los. Com Acesso Total ao Disco,
  o Take4Prune move direto para a Lixeira, sem "Colocar de Volta". Sem ele, o container aparece
  como "sem acesso" e desmarcado, e a falha diz qual permissão liberar.
- **Esvaziar a Lixeira:** app do root continua do root na Lixeira, e o "Esvaziar Lixeira" do
  Take4Prune não consegue apagá-lo. A mensagem de falha passa a indicar o Finder, que pede a senha.
- **Permissões (aceito):** o macOS vai pedir permissão para controlar o Finder, e ler alguns
  dados pode exigir Acesso Total ao Disco. Como a assinatura do app muda a cada versão, talvez
  seja preciso liberar de novo após reinstalar. Sem permissão, o item falha com uma mensagem
  que diz o que liberar.
- **Associação por regra (aceito):** pode faltar algum arquivo de um app. É preferível a
  oferecer o que não é dele.

## Testes

Testes em Go, com pastas temporárias, para: associação exata, por nome e compartilhada;
prefixo parecido; git dentro dos dados; validação de caminhos; app aberto; falha do
app preservando os dados; pendências; serviços; e sobras. Um teste garante que nada disto entra no "Limpar o seguro".
A tela é conferida no app compilado, com um app descartável.

## A cargo de quem constrói

Nomes de tipos e arquivos, cálculo de tamanhos em paralelo, textos finais e ícones.
