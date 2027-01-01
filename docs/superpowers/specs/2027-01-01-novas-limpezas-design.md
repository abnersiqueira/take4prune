# Novas limpezas (0.3.0): desenho

Data: 2027-01-01 · Plataforma: macOS primeiro; Linux e Windows onde a regra for a mesma

## Intenção

Uma limpeza manual liberou dezenas de GB em lugares que a varredura não via. O app passa a cobrir
esses lugares sem afrouxar as garantias do README: na dúvida, Revisar.

## O que entra

| Item | Categoria | Classificação | Regra |
|---|---|---|---|
| Imagens do Android SDK | `dev_runtimes` | Revisar | Nenhum AVD usa a imagem em `image.sysdir.*`, e o `sdkmanager` a instalou (`package.xml`) |
| Pasta `emulator` do SDK | `dev_runtimes` | Revisar | Não existe nenhum AVD |
| Perfis parados do Colima | `docker` | Revisar | `colima list` diz `Stopped` |
| Discos órfãos do Colima | `docker` | Revisar | Sem `in_use_by`, sem instância de mesmo nome e sem citação em outra instância |
| Versões antigas do electron-builder | `installers` | Revisar | Pasta com `builder-debug.yml` e ignorada pelo git; só versões abaixo da mais nova |
| Caches Chromium por descoberta | `electron_caches` | Seguro com o app fechado; Revisar com ele aberto ou sem como saber | Estrutura de perfil Chromium, só nas seis subpastas já aceitas |
| Versões antigas do Codex e do Claude Code | `dev_runtimes` | Revisar | Abaixo da atual e sem processo usando |
| Binários `.old`/`.bak` em `~/.local/bin` | `dev_runtimes` | Revisar | Executável nativo, com o atual ao lado e sem processo usando |
| `crx_cache` do GoogleUpdater | `app_caches` | Seguro | Alvo fixo |
| Dependências em worktrees de agentes e `~/.t3/projects` | as atuais | as atuais | Mesmas regras; em worktree, conta também a atividade do git |

## Decisões

- **Itens novos de Revisar são conferidos de novo na limpeza.** O item guarda um `kind`; antes de
  remover, o motor refaz a busca daquele tipo. Se o item sumiu (um AVD passou a usar a imagem, o perfil foi
  ligado, a versão virou a atual) ou se a lista de arquivos mudou, nada é removido.
- **Um item com vários arquivos usa a ação nova `trash_paths`.** Versões anteriores do app recusam
  uma ação que não conhecem, em vez de apagar a pasta inteira.
- **Falta de resposta nunca libera.** AVD ilegível, `current` ausente, `colima list` com erro ou `lsof`
  indisponível: o item não aparece ou vai para Revisar.
- **App aberto:** apagar cache embaixo do Chromium pode causar erros até reabrir. O item aparece em Revisar,
  com o pedido de fechar o app, e a limpeza recusa enquanto ele estiver aberto. A limpeza diária pula.
- **`latest*.yml`:** o manifesto da versão antiga sai junto com ela, e o texto avisa que ela era a última de
  algum sistema ou canal. Se o manifesto também aponta para um arquivo que fica, a versão não é oferecida.
- **`dist` e `build` com instaladores do electron-builder deixam de ser seguros**, senão "Limpar o seguro"
  levaria de uma vez o que aqui pede revisão.
- **Perfil do Colima** é apagado pelo próprio `colima delete --force --data`, que limpa contexto, configuração
  e disco. O disco órfão é uma pasta: o Colima cria e formata outro se precisar.
- **Trim:** mede o espaço ocupado pelos discos da VM antes e depois, e divide o ganho real entre os itens
  do Docker. Até 3 passadas, com 15 s entre elas, parando quando o ganho chega ao previsto. Falha no trim vira
  um aviso no resultado, nunca falha da limpeza.
- **Total sem repetição:** cada categoria mostra o tamanho dos seus itens, mas os totais gerais contam uma vez o
  que está dentro de outro item. Um item seguro dentro de outro seguro some da lista. Se o
  usuário limpar os dois, o ganho também conta uma vez.

## Fora do escopo

Pastas `~/.<app>` de ferramentas abandonadas, taps do Homebrew, backups pessoais e os `code_sign_clone`, que
são clones APFS e quase não ocupam espaço.

## Corrigido no caminho

- Aberto pelo Finder, o app recebe um `PATH` sem o Homebrew e não achava o `docker`: dizia que ele estava parado.
- `docker system df` pode passar de 10 s na primeira vez; o limite de 4 s escondia todos os itens.
