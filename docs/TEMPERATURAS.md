# Temperaturas do servidor — 0.10.0

A faixa **Temperaturas**, abaixo dos indicadores da Dashboard, apresenta nome,
temperatura em °C e estado de cada sensor real. O painel consulta a API existente
a cada cinco segundos, enquanto visível; não cria serviços ou listeners.

## Coleta e contrato

`GET /api/v1/diagnostics` mantém o grupo `sensors`, com `state`, `source`,
`timestamp` e `value`. Quando disponível, `state` é `real` e `value` contém
objetos com `name`, `celsius` e os limites opcionais `high_celsius` e
`critical_celsius`. Campos antigos e os grupos CPU/memória/disco são preservados.

- Linux: sensores válidos de `/sys/class/hwmon/hwmon*/temp*_input`, com nome do
  chip/rótulo e limites `_max`/`_crit`. Sensores com `_fault=1` são ignorados.
  Se não houver leituras hwmon válidas, usa `/sys/class/thermal/thermal_zone*`,
  incluindo limites `passive`/`hot`/`critical` quando disponíveis.
- GPUs NVIDIA: consulta `nvidia-smi` de índice, nome e temperatura em CSV,
  sem shell, em segundo plano, com uma única consulta simultânea, cache de cinco
  segundos, timeout de três segundos e saída limitada a 64 KiB. Falha ou driver
  ausente limpa a leitura NVIDIA e preserva os sensores do host. A primeira
  consulta pode aparecer no próximo poll.
- Até 128 sensores no total; GPUs disponíveis têm espaço reservado nessa lista.
  Valores não finitos ou fora de -50 a 200 °C são descartados.
- A idade do cache NVIDIA é limitada a 15 segundos. O timestamp combinado
  conserva a idade da leitura NVIDIA, sem apresentá-la como nova a cada request.
  A interface também descarta sensores antigos, futuros, inválidos ou indisponíveis.

## Estados visuais

**Atenção** a partir de `high_celsius` e **Crítico** a partir de
`critical_celsius`. Sem limites válidos, usa 60 °C e 80 °C, como no KoreST e no
Pulse do FluKore. A faixa de atenção nunca ultrapassa a crítica. Abaixo disso,
o estado é **Normal**. Cor e texto indicam o estado, sem depender só da cor.

Sem leituras, mostra **Sensores indisponíveis**. Sem resposta saudável da API,
mostra **Sem conexão com o servidor**, removendo as leituras anteriores. Nomes
são renderizados como texto. Os estados não disparam alertas operacionais.

## Aceite automatizado e rollback

Os testes Go verificam hwmon, fallback térmico, unidades, limites de hardware,
leituras inválidas, falhas de sensor, limite de 128 sensores, parsing NVIDIA,
saída limitada, consulta única concorrente, timeout configurado, cache e falhas.
Os testes React verificam as três faixas, formatação em português, nomes como
texto, indisponibilidade e perda de conexão. O adaptador testa idade e estado.

Validação: `go vet ./...`, `go test -race ./...`, `npm --prefix web run check`,
`npm --prefix web test` e `npm --prefix web run build`; o CI Linux valida também
os caminhos específicos de Linux. O frontend compilado é incorporado ao agente.

Não há mudança de configuração nem migração de dados. O rollback usa o código e
binário anteriores com a configuração existente. Publicar esta versão não instala
nem reinicia serviços em hosts de produção; a atualização operacional segue
`scripts/update-panel.sh --plan` e a aplicação revisada pelo operador.
