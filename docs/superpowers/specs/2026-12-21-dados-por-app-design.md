# Dados por app: desenho

Data: 2026-12-21 · Tamanho: projeto · Plataforma: macOS · Depende do PR #3

## Intenção

Apps acumulam muitos GB sem que o usuário perceba, como o WhatsApp com as mídias das conversas.
O usuário quer descobrir quais são, ver do que é feito esse espaço e apagar **qualquer parte**
pelo Take4Prune.

Medição de 2026-12-21 neste Mac: quatro pastas de `~/Library` somam 57,5 GB, e quase nada é
foto ou vídeo. O Chrome tem 4,3 GB de um modelo de IA; o OrbStack, um disco virtual de 11,2 GB; o
Conductor, 1,6 GB de cópias de agentes. Por isso a tela mostra as pastas grandes **e** os tipos de
mídia, não só os tipos.

**Pronto quando:** o Chrome aparece na lista com os seus mais de 8 GB, o modelo de IA aparece como
uma linha com nome claro, e em um app de teste com mídias dá para apagar só os vídeos com mais de
90 dias, sem que nenhum outro arquivo mude.

## Objetivos

- Mostrar o total real de cada app, inclusive o que só bate pelo nome.
- Dividir os dados de um app em poucas linhas compreensíveis.
- Apagar linhas escolhidas. Mídias aceitam filtro por idade.
- Funcionar no app e na CLI, com o mesmo motor.

## Fora do escopo

- Apps da Apple, como Safari e Gravador, e pastas sem app instalado.
- Escolher arquivo por arquivo, com miniaturas.
- Saber de qual conversa é cada mídia, ou ler o conteúdo de qualquer banco de dados.
- Regras específicas por app para dizer o que ele baixa de novo.

## O que faria disto um fracasso

- Corromper os dados de um app, ou apagar algo que o usuário não viu na tela.
- Um arquivo recente sair com o filtro de idade ligado.
- Qualquer dado daqui entrar no "Limpar o seguro", na limpeza diária ou nos totais da varredura.

## Abordagens

1. **Dentro da tela de apps que já existe (escolhida pelo usuário).** Reaproveita a lista, a
   associação de arquivos, as travas e o histórico. Não cobre apps da Apple.
2. **Tela própria, a partir das pastas de `~/Library`.** Cobriria Safari e pastas sem app, com mais
   código, duas telas parecidas e números que podem divergir.
3. **Categoria na varredura.** Apareceria sozinha, mas deixaria a varredura lenta, inflaria o total
   "para revisar" e não combina com tipo e idade.

## Como funciona

### Tela

O cartão "Desinstalar apps" passa a se chamar "Apps". Abrir um app mostra duas abas: **Dados**,
que é a inicial, e **Desinstalar**, igual à atual.

```
‹ Voltar            WhatsApp            20,6 GB
        [ Dados ]  [ Desinstalar ]

 MÍDIAS      Mais antigas que [Tudo|30|90|365 dias]
 [x] Vídeos       1.204 arquivos       14,2 GB
 [ ] Fotos       18.551 arquivos        3,1 GB
 [ ] Áudios       9.870 arquivos        1,8 GB
 PASTAS E ARQUIVOS GRANDES
 [ ] ChatStorage.sqlite                 0,6 GB
     ! Banco de dados: pode conter conversas ou contas
 Outros (não dá para apagar aqui)       0,9 GB

 1 selecionado · 14,2 GB             [ Apagar ]
```

- Nada vem marcado. Trocar o filtro atualiza contagem e tamanho das mídias; as outras linhas não
  têm idade.
- A confirmação diz quanto sai, que o app será fechado e que não há volta. Para mídias, avisa que
  o app pode não conseguir baixar de novo.
- O texto do botão e da confirmação segue o ajuste da Lixeira.
- Estados: medindo, sem dados, sem acesso (indica o Acesso Total ao Disco), app aberto, falha parcial.

### Total na lista

O tamanho passa a somar também o que só bate pelo nome, como `Google/Chrome`. O app cujo
total inclui isso ganha a marca "inclui itens pelo nome". A aba Desinstalar não muda: esses itens
continuam desmarcados.

### Como os dados viram linhas

Para cada pasta que o PR #3 já associa ao app, exata ou por nome, o motor percorre a árvore e
aplica, de cima para baixo:

1. **Pasta conhecida** vira uma linha, com nome traduzido. A tabela é curta e só dá nomes:
   `OptGuideOnDeviceModel` (modelo de IA do Chrome), `Service Worker`, `IndexedDB`, `Cache`,
   `Code Cache`, `GPUCache` e `Extensions`. Repositório git e pacote também viram uma linha só, para
   o aviso valer para tudo o que está dentro.
2. **Pasta de mídia:** tem 100 MB ou mais, e pelo menos 80% disso é foto, vídeo, áudio ou documento.
   Os arquivos desses tipos entram nas linhas por tipo. Não se aplica à pasta de cima, a que o
   PR #3 associa: ela mistura mídias com bancos e configurações. Também não se aplica a pasta com
   repositório git, a pacotes, como `.photoslibrary`, que quebram se perderem uma foto, nem às pastas
   que todo app em sandbox tem (`Data`, `Data/Library`, `Data/Documents`). O que está em pasta conhecida
   dentro dela, como `Extensions`, nunca conta como mídia.
3. **Pasta comum:** se tem filhas ou arquivos com 100 MB ou mais, desce neles. Se não tem, vira uma
   linha. A pasta de cima sem nada grande vira linha a partir de 10 MB; abaixo disso, e sempre em
   Preferences e LaunchAgents, vai para "Outros".
4. **Arquivo de 100 MB ou mais** que não é mídia vira uma linha, mesmo dentro de pasta de mídia. Um
   banco SQLite, com qualquer nome, leva junto os arquivos `-wal`, `-shm` e `-journal`.
5. O que sobra é somado em **Outros**, sem opção de apagar, para o total sempre fechar.

A regra 2 olha a pasta, e não só a extensão, porque apagar por extensão no app inteiro quebraria programas: as extensões do
Chrome são cheias de `.png`. Um protótipo só de leitura mostrou que a divisão funciona com OrbStack, Chrome,
Orca, Conductor e Gravador: de 1 a 10 linhas por app e até 3,3 s de leitura. No Spark ele juntou tudo em uma
linha, o que levou à exceção da pasta de cima; essa correção ainda não foi medida.

Avisos na linha: banco de dados, disco virtual (`.raw`, `.img`, `.qcow2`, `.vmdk`), repositório git e
associação só pelo nome.

### Idade

Vale a data mais recente entre a modificação do conteúdo e a última alteração do registro do arquivo
(`ctime`). Assim, um vídeo antigo que chegou ontem conta como recente. A data de criação não serve:
no macOS ela recua junto quando o app copia a data original. Em 2.966 mídias reais deste Mac, o `ctime`
deu o mesmo resultado que a data de modificação. Restaurar o Mac de um backup pode fazer tudo
parecer recente; o erro é sempre para o lado de não apagar.

### Remoção

1. Abrir o app grava o que foi mostrado em `~/.take4prune`. A remoção só aceita linhas desse
   registro, como na desinstalação.
2. O app é fechado de forma normal. Se continuar aberto, nada é apagado; o motor confere também.
3. O motor refaz a associação e confere cada linha: a pasta ainda pertence ao app, não está
   na lista de ignorados, não passa por link simbólico e não ganhou um repositório git.
4. Mídias são percorridas de novo, com a mesma regra de tipo e idade. Arquivo criado ou mudado
   depois que a tela mostrou os dados fica, mesmo com o filtro em "Tudo".
5. Linha de pasta ou arquivo sai inteira. As pastas de mídia ficam, vazias, para o app não estranhar.
6. Com a Lixeira ligada, as mídias vão para uma única pasta, `<App> · Vídeos <data>`, com
   as subpastas mantidas, em vez de milhares de arquivos soltos.
7. Falha em um arquivo não interrompe os outros. O resultado diz quantos ficaram e por quê.
8. O histórico recebe uma entrada por linha, com contagem e bytes, sem nomes de arquivos de mídia.

### CLI

- `take4prune apps --app <caminho> --data [--json]`: mostra as linhas.
- `take4prune data --ids <id[@dias],...> [--dry-run] [--json]`: apaga linhas do último registro.
  `id@90` limita a linha ao que tem mais de 90 dias e só vale para mídias; em outra linha, é recusado.

## Riscos

- **WhatsApp não testado:** ele não está neste Mac. Fontes não oficiais colocam as mídias em
  `Group Containers/group.net.whatsapp.WhatsApp.shared/Message/Media`, ao lado do banco de
  conversas. O teste automático imita essa estrutura. O usuário
  decidiu entregar sem a prova real, e o PR precisa dizer isso.
- **Mídia que não volta (aceito pelo usuário):** o app pode não baixar de novo o que foi apagado.
- **Apagar um banco (aceito pelo usuário):** pode apagar conversas ou sair da conta. O aviso fica na
  linha e na confirmação.
- **Pasta que o app baixa de novo:** o modelo de IA do Chrome pode voltar. A tela não promete que o
  espaço fica livre para sempre.
- **Permissão:** containers exigem Acesso Total ao Disco. Sem ele, a linha mostra "sem acesso", nunca 0.

## Testes

Em Go, com pastas temporárias: cada regra de divisão; total igual à soma das linhas com
Outros; `.png` dentro de extensão nunca contado como mídia; limites de idade; arquivo novo após a
tela; SQLite com seus arquivos; link simbólico; app aberto; falha parcial; Lixeira; e a garantia de que
nada disso entra no "Limpar o seguro". As telas são conferidas por imagem e com um app descartável.

## Decisões minhas, para conferir

- Corte de 100 MB por linha (10 MB na pasta de cima) e de 80% para pasta de mídia.
- "Outros" não pode ser apagado ali: mistura configurações e pedaços pequenos. Para isso existe
  a aba Desinstalar.
- "Dados" é a aba inicial, porque é a menos destrutiva.
- Filtros de 30, 90 e 365 dias.

## A cargo de quem constrói

Nomes de tipos e arquivos, leitura em paralelo, extensões de cada tipo, textos finais e ícones.
