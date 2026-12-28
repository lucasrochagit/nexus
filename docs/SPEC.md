# Nexus — Especificação do formato de armazenamento

> Status: **rascunho (v0)**, atualizado em 2026-12-27. Este documento é o contrato entre quem
> **lê** as remote configs (as bibliotecas em Go e TypeScript) e quem **grava** (o dashboard, a
> ser construído). Qualquer sistema que grave configs no Redis precisa seguir esta
> especificação; caso contrário, as aplicações podem não perceber a mudança ou descartar a
> config como inválida.

As palavras **DEVE**, **NÃO DEVE**, **DEVERIA** e **PODE** seguem o sentido da RFC 2119.

## 1. Conceitos

| Termo | Significado |
|---|---|
| **config** | Um valor remoto identificado por uma chave (ex.: `new_checkout_flow`). |
| **namespace** | As configs próprias de uma aplicação (ex.: `checkout-api`). |
| **scope** | Um conjunto de configs compartilhadas por assunto (ex.: `payments`). |
| **scope global** | O scope de nome `global`, com configs comuns a todas as aplicações. |
| **grupo** | Um namespace ou um scope. É a unidade de armazenamento e de aviso de mudança. |
| **prefix** | Prefixo de todas as chaves do Nexus. Padrão: `nexus`. |

Um namespace e um scope PODEM ter o mesmo nome: são grupos diferentes, com chaves diferentes.

Cada ambiente (staging, produção…) usa uma **instância Redis própria**. O formato não tem
conceito de ambiente.

## 2. Regras de nomes

- Nomes de **namespace**, **scope** e **config** DEVEM casar com `^[a-z0-9_-]+$`.
- Em particular, `:`, `{` e `}` são proibidos, pois fazem parte da estrutura das chaves.
- O **prefix** DEVE casar com `^[a-z0-9_-]+$`. Ele está sempre presente, e quem lê e quem grava
  DEVEM usar o mesmo.

## 3. Chaves no Redis

As chaves `{` `}` são **literais**: são *hash tags* do Redis Cluster e mantêm os nomes de um
mesmo grupo no mesmo slot (em Redis standalone elas não têm efeito).

| Nome | Tipo Redis | Conteúdo |
|---|---|---|
| `<prefix>:{<namespace>}:configs` | Hash | configs de uma aplicação |
| `<prefix>:{<namespace>}:changed` | Canal Pub/Sub | aviso de mudança no namespace |
| `<prefix>:scope:{<scope>}:configs` | Hash | configs de um scope |
| `<prefix>:scope:{<scope>}:changed` | Canal Pub/Sub | aviso de mudança no scope |

Em cada Hash, o campo é o nome da config e o valor é um JSON (seção 4).

Exemplo com o prefix padrão:

```
nexus:{checkout-api}:configs
nexus:{checkout-api}:changed
nexus:scope:{global}:configs
nexus:scope:{global}:changed
nexus:scope:{payments}:configs
nexus:scope:{payments}:changed
```

## 4. Formato de uma config

Cada valor do Hash DEVE ser um objeto JSON (UTF-8) com estes campos:

```json
{
  "type": "boolean",
  "value": false,
  "last_modified_at": "2026-12-27T18:09:00Z"
}
```

| Campo | Obrigatório | Descrição |
|---|---|---|
| `type` | sim | Um de `boolean`, `integer`, `float`, `string`, `object`, `array`. |
| `value` | sim | O valor, que DEVE ser compatível com `type` (tabela abaixo). |
| `last_modified_at` | não | Instante da última alteração, em RFC 3339, em UTC (sufixo `Z`). **Apenas informativo**. |

O leitor DEVE ignorar campos desconhecidos, para permitir a evolução do formato.

O dashboard DEVE preencher `last_modified_at`. O leitor NÃO DEVE descartar uma config porque esse
campo está ausente ou inválido: assim, uma edição manual sem a data continua funcionando.

Compatibilidade entre `type` e `value`:

| `type` | `value` aceito |
|---|---|
| `boolean` | `true` ou `false` |
| `integer` | número JSON sem casa decimal nem expoente, no intervalo de `int64` (ver também a seção 4.2) |
| `float` | número JSON finito |
| `string` | string JSON |
| `object` | objeto JSON (`{...}`) |
| `array` | array JSON (`[...]`) |

O escritor DEVE gravar um `integer` sem casa decimal nem expoente: `3000`, e não `3000.0` ou `3e3`.
Go descarta essas outras formas. TypeScript as aceita, porque o JavaScript não consegue
distingui-las depois do `JSON.parse`.

### 4.1 Exemplos de validação

Casos que os leitores usam como referência. Eles estão em
[`testdata/configs.json`](../testdata/configs.json), com outros mais específicos, e todas as
bibliotecas os executam como testes. Um escritor DEVERIA rejeitar na gravação tudo o que
o leitor descartaria. Nos exemplos, `"…"` representa um `last_modified_at` válido.

| Config | Resultado | Motivo |
|---|---|---|
| `{"type":"boolean","value":true,"last_modified_at":"2026-12-27T18:09:00Z"}` | válido | |
| `{"type":"boolean","value":"true","last_modified_at":"…"}` | inválido | string não é `boolean` |
| `{"type":"integer","value":3000,"last_modified_at":"…"}` | válido | |
| `{"type":"integer","value":3000.0,"last_modified_at":"…"}` | inválido em Go, aceito em TypeScript | tem casa decimal |
| `{"type":"integer","value":1e3,"last_modified_at":"…"}` | inválido em Go, aceito em TypeScript | tem expoente |
| `{"type":"integer","value":3000.5,"last_modified_at":"…"}` | inválido | tem parte fracionária |
| `{"type":"integer","value":9007199254740993,"last_modified_at":"…"}` | válido em Go, inválido em TypeScript | acima do limite da seção 4.2 |
| `{"type":"integer","value":9223372036854775808,"last_modified_at":"…"}` | inválido | fora do intervalo de `int64` |
| `{"type":"float","value":0.05,"last_modified_at":"…"}` | válido | |
| `{"type":"float","value":3,"last_modified_at":"…"}` | válido | inteiro é um número finito |
| `{"type":"string","value":"","last_modified_at":"…"}` | válido | string vazia é permitida |
| `{"type":"string","value":null,"last_modified_at":"…"}` | inválido | `null` não é aceito em nenhum tipo |
| `{"type":"object","value":{"max_items":10},"last_modified_at":"…"}` | válido | |
| `{"type":"object","value":[1,2],"last_modified_at":"…"}` | inválido | array não é `object` |
| `{"type":"array","value":["pix","card"],"last_modified_at":"…"}` | válido | |
| `{"type":"array","value":{},"last_modified_at":"…"}` | inválido | objeto não é `array` |
| `{"type":"duration","value":30,"last_modified_at":"…"}` | inválido | `type` desconhecido |
| `{"type":"boolean","value":true}` | válido | `last_modified_at` é opcional |
| `{"type":"boolean","value":true,"last_modified_at":"27/12/2026"}` | válido | a data fora do formato é ignorada |
| `{"type":"boolean","value":true,"last_modified_at":"…","owner":"time-x"}` | válido | campos desconhecidos são ignorados |
| `{"type":"boolean","value":tru` | inválido | JSON malformado |

### 4.2 Limite de inteiros em JavaScript

O `number` do JavaScript só representa inteiros sem perda entre −(2^53−1) e 2^53−1
(±9.007.199.254.740.991).

- Em Go, `integer` aceita todo o intervalo de `int64`.
- Em TypeScript, um `integer` fora do limite é tratado como config inválida: log + fallback.
- Dentro de um `object` ou `array`, o `JSON.parse` arredonda números acima do limite **sem
  aviso**.
- O dashboard DEVERIA alertar ao salvar um número acima do limite, inclusive dentro de `object`
  e `array`, informando que ele não funcionará em projetos TypeScript.
- Um escritor em JavaScript ou Flutter web tem a mesma limitação e DEVE tratar esses números sem
  convertê-los para o número comum da linguagem (por exemplo, com `BigInt`).
- Para valores maiores, como IDs longos, use `string`.

## 5. Protocolo de escrita

Toda alteração é feita em dois passos: **gravar** e, depois que a gravação der certo, **avisar**
no canal do grupo. O leitor ignora o conteúdo da mensagem: ela só indica que o grupo mudou.

### 5.1 Criar ou atualizar

```
HSET    nexus:{checkout-api}:configs new_checkout_flow '{"type":"boolean","value":true,"last_modified_at":"2026-12-27T18:09:00Z"}'
PUBLISH nexus:{checkout-api}:changed 1
```

Várias configs do mesmo grupo PODEM ser gravadas em um único `HSET`, seguido de um único
`PUBLISH`.

### 5.2 Remover

```
HDEL    nexus:{checkout-api}:configs new_checkout_flow
PUBLISH nexus:{checkout-api}:changed 1
```

### 5.3 Esvaziar um grupo

```
DEL     nexus:{checkout-api}:configs
PUBLISH nexus:{checkout-api}:changed 1
```

### 5.4 Edições simultâneas

Para não sobrescrever a alteração de outra pessoa, o escritor DEVERIA conferir, antes de gravar,
se o valor atual ainda é o que foi exibido para edição. A conferência e a gravação precisam ser
atômicas (`WATCH`/`MULTI`/`EXEC` ou um script Lua).

### 5.5 Por que avisar

No modo `memory`, as bibliotecas só recarregam um grupo ao serem avisadas. Uma escrita sem
`PUBLISH` só chega às aplicações se o servidor tiver keyspace notifications (seção 6.1), se a
aplicação tiver ligado a recarga periódica, ou em uma reconexão ou reinício.

## 6. Configuração do Redis

### 6.1 Keyspace notifications (opcional)

Com elas, o próprio Redis avisa quando uma chave muda, o que inclui edições manuais pelo
`redis-cli`. Vêm desligadas por padrão. Para ligar:

```
CONFIG SET notify-keyspace-events Kgh
```

O valor substitui a configuração atual: se o servidor já usa outras opções, some a elas. Em Redis
Cluster, cada nó só avisa sobre as próprias chaves, então uma edição manual pode não ser percebida.

### 6.2 Onde guardar as configs

Recomendado, em ordem de preferência:

1. Uma instância exclusiva, com `maxmemory-policy noeviction`.
2. Um DB exclusivo, em uma instância que não remova chaves sem expiração.

A remoção de chaves por falta de memória vale para a **instância inteira**. Com uma política como
`allkeys-lru`, as configs podem ser apagadas mesmo em um DB exclusivo. As chaves do Nexus NÃO
DEVEM ter expiração.

O Redis DEVERIA ter persistência (RDB ou AOF). Se ele reiniciar vazio, para as aplicações é como se as
configs tivessem sido apagadas, e elas passam a usar os fallbacks.

O Redis Cluster só tem o DB 0. O Pub/Sub não é separado por DB: com o mesmo prefix em dois DBs da
mesma instância, um aviso causa recargas desnecessárias, mas inofensivas.

### 6.3 Isolamento

A separação entre namespaces e scopes evita acesso por engano, mas não é segurança: quem tem a
credencial do Redis lê todos os grupos. Para bloquear de fato, use as ACLs do Redis. **Segredos
não devem ser guardados em remote config.**

## 7. Comportamento do leitor (informativo)

- No modo `memory`, carrega cada grupo com `HGETALL`; no modo `direct`, lê cada config com `HGET`.
- Uma config inválida é **descartada** e registrada em log; as demais do grupo são carregadas
  normalmente.
- Um grupo que não existe é carregado vazio, sem erro.
- Se a carga de um grupo falhar, o leitor mantém os últimos valores válidos.
