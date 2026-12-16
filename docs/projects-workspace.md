# Área de projetos

A página **Projetos** reúne os sites locais em uma lista compacta e mostra as ferramentas do projeto selecionado em um painel de detalhes. Cada linha informa o nome, o caminho, a stack e as tags do projeto. Os botões da linha executam seus atalhos preferidos; selecionar a linha abre seus detalhes.

## Workspaces

Em **Novo workspace**, crie grupos como “Clientes” ou “Pessoal”. Cada projeto pode pertencer a um workspace e ter várias tags. Arraste um projeto para o cabeçalho de destino ou use o seletor da linha. **Sem grupo** reúne os projetos sem workspace.

Clique no cabeçalho para recolher o grupo. Você pode reordenar os workspaces, renomeá-los ou excluí-los. Ao excluir um workspace, seus projetos passam para **Sem grupo**. O LaraEnv guarda a organização em `config.json` e mostra o nome do workspace ao lado do projeto na Central de Comandos.

## Busca, tags e páginas

Use a busca para encontrar projetos pelo nome, pelo caminho ou pelas tags. O filtro **Tags de clientes** mostra a quantidade de projetos associada a cada tag. **Todas as tags** inclui todos os projetos; **Sem tags** mostra os que ainda não receberam uma tag. Também é possível buscar uma tag no seletor ou usar uma tag da lista como filtro.

A busca pode ser combinada com os filtros de workspace e de tag. **Limpar filtros** volta à lista completa. Quando nenhum projeto corresponde aos filtros, a página informa que não há resultados.

A lista mostra 10 projetos por página por padrão, com opções de 20 ou 50 em **Projetos por página**. A paginação informa o intervalo visível, o total de resultados e a página atual. Ao mudar a busca, o filtro ou a quantidade por página, a lista ajusta a paginação. Se uma atualização ou exclusão reduzir o número de páginas, a página atual também é ajustada.

O painel acompanha apenas um projeto visível na página atual. Se uma mudança de filtro ou de página tirar o projeto selecionado da lista visível, a seleção é limpa. O mesmo acontece quando o projeto deixa de existir após uma atualização ou exclusão.

## Comandos de framework

Abra **Comandos** na linha de um projeto para ver as ações disponíveis. O LaraEnv oferece comandos Artisan em projetos Laravel e comandos WP-CLI quando o executável está disponível em projetos WordPress. Os scripts `build` e `dev` aparecem quando existem no `package.json`. **dev** usa o servidor de desenvolvimento gerenciado pelo LaraEnv.

Fixe até dois comandos para executá-los diretamente da lista. Em **Adicionar comando personalizado**, escolha como acompanhar a execução: **Mostrar saída**, **Avisar ao concluir**, **Mostrar links** ou **Abrir terminal**. A opção **Confirmar antes de executar** pede confirmação a cada uso. O comando Laravel `migrate:fresh --seed` sempre pede confirmação antes de apagar as tabelas. A Central de Comandos oferece as mesmas ações ao digitar o nome do projeto seguido de um espaço.

## Atalhos da lista e tema

Use **Personalizar ações** para escolher até dois atalhos por linha entre editor, navegador, terminal, Git e pasta. Escolha **Oculto** nos espaços que não deseja usar. A escolha vale para todos os projetos e fica salva neste dispositivo. O editor e o terminal respeitam suas preferências de aplicativo e comandos personalizados.

Para atualizar um projeto, selecione a linha e abra a aba **Git** nos detalhes. Confira a branch e o destino remoto e clique em **Pull**. O atalho **Git** abre essa mesma aba diretamente, sem iniciar um terminal ou executar o Pull.

Para escolher os arquivos do próximo commit, abra **Git → Alterações locais**. Marque uma pasta inteira ou clique no nome de cada arquivo. Use **Shift + clique** para selecionar um intervalo. O contador da pasta mostra quantos arquivos estão marcados. Clique em **Preparar** e confira **Alterações preparadas** antes de fazer o commit. Arquivos que já estavam preparados também entram no commit. Use **−** para retirar um deles sem perder as edições no disco.

Os atalhos aparecem na ordem escolhida. Escolher um atalho que já está no outro espaço troca suas posições. **Restaurar padrão** volta à combinação editor e navegador.

As cores da lista, do painel e do projeto selecionado acompanham o tema definido nas configurações do LaraEnv. Ao mudar o tema, a tela de Projetos usa as mesmas cores de superfície e destaque das outras telas.

## Painel do projeto

Selecione um projeto para ver suas configurações de runtime e ferramentas. O painel organiza as ações em **Acesso rápido**, **Link público de teste**, **Desenvolvimento** (incluindo o worker de fila do Laravel), **Scripts do projeto**, runtimes, **Ferramentas do projeto** e **Informações do projeto**, conforme os recursos disponíveis. O caminho e o domínio têm controles para copiar seus valores.

As ações já disponíveis continuam no painel e nos seus menus:

- Abrir o navegador, a pasta, o editor, o terminal e os agentes, respeitando as preferências salvas e os seletores de editor e terminal.
- Usar comandos personalizados, ajustar os comandos padrão e escolher PHP e Node automaticamente ou por versão, com acesso aos Downloads quando necessário.
- Iniciar, parar e consultar os logs do servidor Dev, configurar seu comando e iniciar, parar ou reiniciar o worker de fila com argumentos próprios.
- Configurar tags, HTTPS e proxy, editar o virtual host, acessar cron e histórico e executar o [Site Doctor](site-doctor.md).
- Criar novos projetos e excluir projetos pelas ações existentes.

Em janelas largas, a lista e os detalhes aparecem lado a lado. Em janelas mais estreitas, como 900 ou 720 pixels de largura, os detalhes aparecem sobre a lista. Use **Fechar detalhes do projeto** ou **Escape** para fechar esse painel. O foco permanece no painel enquanto ele está aberto e retorna à lista ao fechar.

## Editar arquivos de ambiente

Em **Projetos**, selecione um projeto e abra a aba **Env**. Escolha um arquivo `.env` ou `.env.*` na raiz do projeto. O editor aceita arquivos de texto UTF-8 de até 1 MiB e indica quais chaves de `.env.example` faltam no arquivo selecionado. No `.env`, ele também marca as chaves que o LaraEnv pode atualizar, como `APP_URL` e, nos projetos em que o LaraEnv registrou a criação do banco, as configurações de conexão.

Marque **Fazer backup antes de salvar** para guardar a versão anterior em `backups\<projeto>\env\`, dentro da pasta de configuração do LaraEnv. Para recuperá-la, escolha a cópia em **Backups**, clique em **Restaurar backup** e confirme a substituição do arquivo. Se outro programa alterar o arquivo enquanto você edita, use **Comparar com o disco** para conferir as diferenças.

## Compartilhar um projeto para teste

O Cloudflare Quick Tunnel gera um endereço HTTPS temporário para o projeto, sem exigir conta ou domínio próprio. Qualquer pessoa com o link pode abrir o site enquanto o túnel estiver ativo.

1. Inicie o servidor web pelo LaraEnv e confira se o site abre pelo domínio local do projeto. O túnel também funciona com HTTPS local e projetos atendidos por proxy.
2. Em **Projetos**, selecione o projeto. Em **Link público de teste**, clique em **Criar link público**. No primeiro uso, se precisar do `cloudflared`, o LaraEnv baixa o executável oficial para Windows x64 e verifica seu SHA-256.
3. Quando o endereço aparecer, clique em **Copiar link** e compartilhe-o. O túnel continua ativo se você minimizar o LaraEnv na bandeja.
4. Clique em **Encerrar túnel** para desativar o link. Sair do LaraEnv também encerra o túnel. Para compartilhar de novo, clique em **Criar link público** e copie o novo endereço em `trycloudflare.com`.

Se o site redirecionar o visitante para o domínio local ou tentar carregar scripts de `localhost`, ajuste essas URLs na aplicação. Use caminhos relativos ou endereços que o visitante consiga abrir.

A Cloudflare destina os Quick Tunnels a testes. Cada túnel aceita até 200 requisições simultâneas e retorna HTTP 429 quando esse limite é excedido. Server-Sent Events (SSE) exigem outra forma de acesso. [Limites dos Quick Tunnels](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/#limitations)

## Desenvolvimento, scripts e comandos

**Desenvolvimento** também está disponível para projetos que usam apenas `package.json`, mesmo sem um framework reconhecido. Use **Iniciar Dev** e **Parar Dev** para controlar o processo gerenciado pelo LaraEnv e **Logs** para acompanhar sua saída. **Configurar comando** permite ajustar o comando usado por esse processo, por exemplo, para escolher o script de desenvolvimento do projeto.

**Scripts do projeto** lê os scripts declarados no `package.json`. O seletor mostra `dev`, `watch`, `build` e nomes personalizados somente quando esses scripts existem no arquivo. Use **Atualizar scripts** depois de editar o `package.json` ou **Tentar novamente** caso a leitura falhe. Ao executar um script, o LaraEnv usa o gerenciador de pacotes resolvido para o projeto, como npm, pnpm, Yarn ou Bun.

O campo **Comando personalizado** permite executar outro comando na pasta do projeto. Tanto os scripts quanto os comandos personalizados abrem um novo terminal integrado, respeitando o shell e as versões de PHP e Node do projeto. A saída permanece no terminal quando uma tarefa, como `build`, termina. Para encerrar comandos contínuos, como `dev` e `watch`, use **Ctrl+C** nesse terminal.

Executar um script ou um comando personalizado não altera o comando Dev salvo. Essa execução também não adiciona argumentos de servidor, como `--port`, a tarefas como `build`.

## Logs da aplicação

**Ferramentas do projeto → Logs da aplicação** está disponível em todos os projetos. No Laravel, a pasta padrão é `storage/logs`. No WordPress, o leitor usa `wp-content/debug.log` quando `WP_DEBUG` e `WP_DEBUG_LOG` estão habilitados por definições literais em `wp-config.php`. Um caminho literal de `WP_DEBUG_LOG` também é aceito se apontar para um arquivo `.log` dentro do projeto. Os logs do WordPress são exibidos como texto simples, com busca e identificação do arquivo.

Se o logging do WordPress estiver desabilitado, o painel informa quais opções habilitar. Se depender de variáveis de ambiente, condições, includes ou de uma pasta de conteúdo personalizada, o painel informa que não conseguiu resolver a configuração; ele nunca executa PHP nem altera `wp-config.php`. Use **Pasta de logs** para escolher a pasta manualmente nesses casos.

Em **Pasta de logs**, informe um caminho relativo dentro do projeto, como `var/log`. A preferência é salva localmente por projeto e vale após reiniciar o aplicativo. O leitor examina arquivos `.log` diretamente nessa pasta, sem recursão. Projetos genéricos mostram texto simples; projetos Laravel mantêm o parsing estruturado. **Restaurar detecção automática** remove a preferência; projetos genéricos voltam a pedir uma pasta. Pastas que ainda não existem podem ser salvas antes de a aplicação criar o primeiro log.

Use **Arquivo** para consultar um arquivo específico. **Limpar log** só fica disponível após escolher um arquivo; a confirmação mostra seu caminho e avisa que todo o conteúdo será removido permanentemente. Cancelar não altera o arquivo. Confirmar esvazia apenas esse arquivo, sem removê-lo, e atualiza o painel. Uma aplicação em execução pode escrever novas entradas imediatamente. Se a limpeza falhar, as entradas anteriores permanecem visíveis com um aviso.

Em **Ferramentas do projeto → Logs da aplicação**, consulte os arquivos `*.log` diretamente em `storage/logs`: além de `laravel.log` e `laravel-AAAA-MM-DD.log`, o leitor encontra canais como `payments.log`, `queue-AAAA-MM-DD.log` e `php-deprecation-warnings.log`. O painel mostra horário, nível, arquivo de origem e mensagem. Expanda **Stack trace / detalhes** para ler a continuação de uma entrada. A busca também encontra nomes dos arquivos e texto dentro dos detalhes; combine-a com o filtro de nível.

Quando uma entrada termina com contexto JSON no formato padrão do Monolog, a mensagem aparece separada de **Contexto** e, quando presente, **Dados extras**. Expanda objetos e listas para inspecionar os campos; strings, números, booleanos e valores nulos mantêm seus tipos visíveis. IDs numéricos grandes são exibidos sem arredondamento. A busca inclui chaves e valores mesmo nas seções fechadas. Abrir uma seção pausa o acompanhamento para manter a entrada em leitura.

O leitor aceita contexto em uma linha, JSON formatado em várias linhas e as quebras de linha de exceções do Monolog. Contexto inválido, incompleto ou com mais de 16 níveis de aninhamento permanece como texto. A entrada reunida é limitada a 16 KiB; o aviso de conteúdo truncado também cobre esse limite. Chaves sensíveis e seus valores aninhados são ocultados antes da criação da árvore e das linhas retornadas pela API. JSON válido no fim de uma mensagem pode ser interpretado como contexto, pois o formato padrão não tem um delimitador exclusivo para esse campo.

Enquanto o painel está aberto, ele consulta os logs a cada 1,5 segundo após a leitura anterior terminar. Subir a rolagem, abrir detalhes ou usar **Pausar acompanhamento** mantém o trecho visível parado. **Acompanhar recentes** volta ao último resultado. **Atualizar logs** retoma o acompanhamento e tenta uma nova leitura. Fechar o painel encerra as consultas.

A leitura é limitada a até 200 entradas recentes, até oito arquivos e limites de tamanho por arquivo e por resposta; um aviso indica conteúdo omitido. A cada atualização, o leitor redescobre os arquivos e seleciona os oito modificados mais recentemente, com desempate pelo nome em ordem decrescente. As entradas reconhecidas são reunidas pela data do cabeçalho. A descoberta examina no máximo 4096 nomes por leitura. Ausência de arquivos, arquivos vazios, filtros sem resultados e falhas de leitura aparecem separadamente. Se a atualização falhar, o resultado anterior permanece visível com um aviso. Quando não há entradas com cabeçalhos reconhecidos, o painel mostra texto simples. A ocultação de segredos do leitor de diagnóstico também se aplica a este painel.

O leitor ignora diretórios, subpastas e backups com outras extensões, como `.log.1` e `.log.gz`. Não executa `config/logging.php`; somente a limpeza confirmada escreve no arquivo selecionado. A pasta precisa permanecer dentro do projeto e os arquivos dentro dela; links que escapem desses limites são rejeitados. Serviços remotos e abertura dos logs no terminal ficam fora deste escopo.

## Filas do Laravel

Projetos Laravel mostram **Worker de fila**, com os controles para iniciar, parar e reiniciar o worker. O menu da fila permite configurar seus argumentos. Esses controles e os parâmetros salvos continuam disponíveis independentemente dos scripts Node do projeto.

## Serviços compartilhados e processos do projeto

O estado **Servidor web em execução** ou **Servidor web parado** informa o estado global do processo do servidor web. Os pools PHP também são compartilhados por versão e podem atender vários projetos. As configurações de PHP e Node continuam sendo específicas de cada projeto.

O servidor **Dev** e o worker de fila pertencem ao projeto selecionado. Seus controles de iniciar e parar operam esses processos específicos. Para verificar a configuração de um site, use **Diagnóstico**; os resultados de saúde do Site Doctor são apresentados no seu próprio modal.
