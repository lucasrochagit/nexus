# Nexus — Decisões de design das bibliotecas

> Status: **rascunho (v0)**, atualizado em 2026-12-27.
> Vale para as bibliotecas em Go e TypeScript. O contrato de armazenamento (chaves, formato JSON,
> protocolo de escrita) está em [`SPEC.md`](SPEC.md). Este documento registra **o que** foi
> decidido e **por quê**.

## Objetivo

Bibliotecas que entregam remote configs (booleanos, inteiros, floats, strings, objetos e arrays
JSON) para aplicações de backend, lidas do Redis ou de um provider fornecido por quem usa.

**Fora do escopo da v1:** escrita de configs (feita pelo dashboard), controle de acesso, segredos,
herança entre scopes, conceito de ambiente, regras por usuário e uso no navegador.

## Visão geral

```
          dashboard (futuro)                        aplicação
                │ grava e avisa (SPEC.md §5)             │ get(chave, fallback)
                ▼                                        ▼
   ┌───────────── Redis ─────────────┐          ┌───── biblioteca ──────┐
   │ nexus:{app}:configs      (Hash) │          │ modos memory e direct │
   │ nexus:{app}:changed     (canal) │◄─────────│ validação, logs,      │
   │ nexus:scope:{x}:configs  (Hash) │ provider │ fallbacks             │
   │ nexus:scope:{x}:changed (canal) │          │                       │
   └─────────────────────────────────┘          └───────────────────────┘
```

## Exemplo de uso

```go
rc, err := nexus.New(nexus.Options{
    Namespace: "checkout-api",
    Scopes:    []string{"payments"}, // "global" não precisa ser declarado
    Provider:  redisprovider.New(rdb),
})
if err != nil {
    log.Fatal(err) // opções inválidas: erro de programação
}
if err := rc.Start(ctx); err != nil {
    slog.Warn("remote config indisponível, usando fallbacks", "err", err) // ou Fatal: a aplicação decide
}
defer rc.Close()

rc.GetBool(ctx, "new_checkout_flow", false)
rc.Global().GetBool(ctx, "maintenance", false)
rc.Scope("payments").GetInt(ctx, "timeout_ms", 3000)
```

```ts
const rc = new Nexus({
  namespace: "checkout-api",
  scopes: ["payments"], // "global" não precisa ser declarado
  provider: new RedisProvider({ client: redis }),
});
await rc.start({ timeoutMs: 5000 });

await rc.getBool("new_checkout_flow", false);
await rc.global.getBool("maintenance", false);
await rc.scope("payments").getInt("timeout_ms", 3000);

await rc.close();
```

## Decisões

### D1. Dois modos de leitura, com `memory` como padrão

O modo é definido na criação e não precisa ser informado.

| | `memory` (padrão) | `direct` |
|---|---|---|
| Leitura | Da memória | Uma ida ao provider por leitura |
| Mudança no valor | Recarrega as configs ao ser avisado | Vale na próxima leitura |
| Redis fora do ar | Usa o último valor conhecido | Log + fallback |
| `start` | Carrega os grupos e passa a ouvir mudanças | Testa a conexão |

**Por quê:** `memory` é rápido e resiste a quedas. `direct` atende quem prefere sempre o valor
atual e aceita o custo de rede e a dependência do Redis em cada leitura.

### D2. Mesma assinatura nos dois modos

Toda leitura usa `await` em TypeScript e recebe `ctx` em Go, mesmo em `memory`.

**Por quê:** trocar de modo muda só a configuração, não o código que lê.

### D3. Leitura nunca falha: log + fallback

Uma leitura não lança exceção nem retorna `error`. Sempre que não for possível entregar a config,
a biblioteca registra o motivo em log e devolve o fallback.

| Situação | Resultado |
|---|---|
| Chave não encontrada | Log + fallback |
| Tipo diferente do pedido, ou erro ao interpretar o valor | Log + fallback |
| Scope não declarado | Log + fallback |
| Leitura antes da primeira carga (`memory`) | Log + fallback |
| Provider inacessível em `direct` | Log + fallback |
| Provider inacessível em `memory`, já carregado | Último valor conhecido; log da falha |

O fallback é informado em cada chamada. Usar fallbacks diferentes para a mesma chave é
responsabilidade da aplicação.

### D4. Bibliotecas somente leitura

Só o dashboard grava. O formato no Redis é um contrato entre sistemas, documentado na `SPEC.md`.

**Por quê:** aplicações consumidoras não devem conseguir alterar configs de produção.

### D5. Namespace, scope global e scopes declarados

| A aplicação acessa | A aplicação não acessa |
|---|---|
| As configs do próprio namespace | As do namespace de outra aplicação |
| As do scope global, sem declarar | As de scopes não declarados |
| As dos scopes declarados na criação | |

- O namespace é obrigatório.
- O scope global tem um atalho: `rc.Global()` em Go, `rc.global` em TypeScript.
- **Sem herança**: um scope não sobrescreve outro, e o código mostra de onde vem cada valor.
- A declaração dos scopes vale nos dois modos, para que trocar de modo não mude o comportamento.
- Namespaces e scopes têm chaves diferentes no Redis; declarar o nome de outra aplicação em
  `scopes` não dá acesso às configs dela.
- É organização, não segurança (`SPEC.md` §6.3).

### D6. Um Hash por grupo, com prefixo sempre presente

O nome do prefixo é configurável (padrão `nexus`), mas ele não pode ser desligado.

**Por quê:** `HGETALL` carrega o grupo inteiro de forma atômica; uma chave por config exigiria
`SCAN`. O prefixo evita colisões e, com Hash, aparece só no nome do grupo.

### D7. Atualização no modo `memory`

| Provider tem `subscribe` | Recarga periódica | Resultado |
|---|---|---|
| Sim | Desligada | Atualiza ao receber o aviso e ao reconectar (padrão com Redis) |
| Sim | Ligada | O mesmo, com a recarga como garantia extra |
| Não | Ligada | Atualiza a cada intervalo |
| Não | Desligada | Carrega só no `start`; registra um log de alerta |

- A recarga periódica vem **desligada**, para não forçar consultas que a aplicação não quer. Liga
  ao informar `RefreshInterval` (Go) ou `refreshIntervalMs` (TypeScript).
- Um aviso recarrega **todos** os grupos da aplicação, não só o que mudou. São poucos por aplicação, e
  assim a biblioteca não precisa controlar quais estão pendentes.
- Avisos que chegam durante uma recarga viram **uma única recarga** a mais, feita ao terminar.
- Cada grupo é trocado inteiro: uma leitura nunca vê um grupo pela metade.
- **Sem contador de versão.** O design anterior usava uma chave `:version` para decidir se devia
  recarregar; os avisos cumprem esse papel, e a escrita fica mais simples.

### D8. Falhas de carga

Os últimos valores válidos são sempre mantidos.

A biblioteca registra o erro em log e tenta de novo a cada 10 segundos, mesmo com a recarga
periódica desligada. Vale para qualquer erro, inclusive uma senha errada.

**Por quê:** separar falhas temporárias de permanentes obrigaria quem cria um provider a classificar
cada erro. Uma tentativa a cada 10 segundos não pesa, e a aplicação se recupera sozinha quando o problema é
corrigido.

Config inválida e grupo inexistente não são falhas de carga (`SPEC.md` §7).

### D9. Inicialização em duas etapas

- A criação só valida as opções, sem acessar a rede.
- `start` se inscreve nos avisos e faz a primeira carga. Se uma das duas falhar, informa o erro, e a aplicação decide se para ou segue
  com os fallbacks. Se seguir, a biblioteca continua tentando em segundo plano, conforme D8.
- `close` encerra a sincronização e fecha só o que a biblioteca abriu.
- `Ready()` (Go) ou `ready` (TypeScript) indica se o `start` já foi concluído com sucesso, na
  chamada inicial ou em uma nova tentativa. Serve para o health check da aplicação. Depois de
  verdadeiro, não volta a falso se o Redis cair.

### D10. Contrato do provider

| Método | Obrigatório | Para que serve |
|---|---|---|
| `get(group, key)` | Sim | Buscar uma config (`direct`) |
| `getAll(group)` | Sim | Carregar um grupo (`memory`) |
| `subscribe(groups, onChange)` | Não | Avisar que alguma config mudou |
| `close()` | Não | Encerrar o que o provider abriu |

```go
type Provider interface {
    Get(ctx context.Context, group Group, key string) (data []byte, found bool, err error)
    GetAll(ctx context.Context, group Group) (map[string][]byte, error)
}

// Opcionais, detectadas pela biblioteca.
type Subscriber interface {
    Subscribe(ctx context.Context, groups []Group, onChange func()) error
}
// io.Closer
```

```ts
type Group = { kind: "namespace" | "scope"; name: string };

interface Provider {
  get(group: Group, key: string): Promise<string | undefined>;
  getAll(group: Group): Promise<Record<string, string>>;
  subscribe?(groups: Group[], onChange: () => void): Promise<void>;
  close?(): Promise<void>;
}
```

`kind` separa o namespace de uma aplicação de um scope. Os dois podem ter o mesmo nome e guardar
configs diferentes, então o nome sozinho não basta.

Regras para quem cria um provider:

1. **Diferenciar "não existe" de "falhou".** Senão, uma queda pareceria remoção de configs.
2. **Só transportar.** Devolve o JSON da config (`SPEC.md` §4) como texto; a biblioteca valida,
   registra os logs e aplica o fallback.
3. **Avisar só que algo mudou.** A biblioteca busca os valores. Avisos repetidos ou fora de ordem não
   causam problema.
4. **Avisar ao reconectar**, porque avisos podem ter se perdido.

`subscribe` começa a escutar e retorna; a escuta dura até o `close`. Em Go, o `ctx` limita só a
inscrição.

### D11. Provider de Redis

- Aceita um **client pronto** ou uma **URL**. Quem cria a conexão a fecha.
- Escuta o canal `:changed` e as keyspace notifications (`SPEC.md` §6.1). As duas podem avisar da
  mesma alteração, e o pior caso é recarregar duas vezes, com o mesmo resultado. Não há opção para escolher uma
  delas, porque escolher keyspace com o recurso desligado no servidor deixaria a aplicação sem
  atualizações.
- Em Go, usa `go-redis` e fica no pacote `redisprovider`, no mesmo módulo do núcleo. A biblioteca
  tem um só `go.mod` e uma só versão. O núcleo não importa o `go-redis`: quem não usa o provider de
  Redis não o leva para o binário, embora ele apareça entre as dependências do módulo.
- Em TypeScript, usa `node-redis`. `ioredis` pode entrar depois como outro provider. A inscrição
  exige uma conexão dedicada, que o provider abre e fecha.

### D12. `LocalProvider`

Entrega valores definidos no código, para testar uma aplicação sem Redis:

```go
localprovider.Provider{
    Namespace: map[string]any{"new_checkout_flow": true},
    Global:    map[string]any{"maintenance": false},
    Scopes:    map[string]map[string]any{"payments": {"max_amount": 500}},
}
```

```ts
new LocalProvider({
  namespace: { new_checkout_flow: true },
  global: { maintenance: false },
  scopes: { payments: { max_amount: 500 } },
});
```

O tipo da config vem do valor. Em Go, `500` é `integer` e `500.0` é `float`.

### D13. Leitura por tipo

`getBool`, `getInt`, `getFloat`, `getString` e `getObject`.

- `getInt` só aceita `integer`. `getFloat` aceita `float` e `integer`.
- `getObject` aceita `object` e `array`.
- Em Go, `GetObject` é um método genérico, o que exige Go 1.27 ou mais novo:
  `client.GetObject(ctx, "limits", Limits{})`. O JSON é decodificado a cada chamada, para que alterar
  o resultado não afete a memória.
- Go tem também um `Get` genérico, que converte qualquer config para o tipo do fallback. Não confere
  o tipo da config, só se o valor cabe. Usá-lo é escolha da aplicação, e os cuidados estão no
  [`README.md` da biblioteca](../go/README.md). TypeScript não tem um equivalente, porque os tipos não
  existem em runtime.
- Em TypeScript, os objetos são **congelados** na carga, pelo mesmo motivo.
- Não há validador na v1: cadastrar o objeto no formato certo é responsabilidade de quem usa.
- Inteiros acima de 2^53−1 não funcionam em TypeScript (`SPEC.md` §4.2).

### D14. Tempo limite no modo `direct`

`ReadTimeout` (Go) ou `readTimeoutMs` (TypeScript) limita quanto uma leitura espera pelo provider.
O padrão é 500 ms. Se o tempo acabar: log + fallback.

### D15. Logs

- Um log repetido da mesma chave e motivo sai no máximo uma vez por intervalo, com o total de
  repetições. O padrão é 1 minuto. Para registrar todos, use `LogAllFallbacks: true` em Go e
  `logAllFallbacks: true` em TypeScript.
- A opção é `FallbackLogInterval: time.Minute` em Go e `fallbackLogIntervalMs: 60_000` em
  TypeScript.
- Em Go, o logger é um `*slog.Logger`; se omitido, `slog.Default()`.

**Por quê:** uma chave ausente em uma rota movimentada geraria centenas de logs por segundo.

### D16. Organização da biblioteca em Go

- Na raiz de `go/` fica só o que quem usa a biblioteca enxerga como `nexus`.
- O que é interno fica em `internal/`, um pacote por assunto, e pode mudar sem quebrar ninguém.
- Cada provider tem o próprio pacote: `localprovider` e `redisprovider`.

**Por quê:** é a organização mais comum em bibliotecas Go. A pasta define o import, então a raiz é a
API pública.

### D17. Organização em monorepo

SPEC, casos de teste, bibliotecas e dashboard ficam no repositório `nexus`.

**Por quê:** uma mudança no contrato e nas bibliotecas entra no mesmo PR. Repositórios separados
só compensariam com equipes separadas.

## Implementação futura

- **`onChange` (Go e TypeScript):** avisar a aplicação quando uma config muda, para valores lidos
  uma única vez (nível de log, tamanho de pool). Só no modo `memory`. Em Go, a função rodaria em
  outra goroutine e precisaria ser segura para uso concorrente.
- **Validador no `getObject` (TypeScript):** terceiro parâmetro opcional, compatível com a
  interface Standard Schema.
- **Regras por usuário**, cidade ou porcentagem.
- **Métricas (`OnEvent`):** hook chamado a cada carga, falha e fallback, para ligar a biblioteca em
  Prometheus ou OpenTelemetry.
- **`Lookup`:** leitura de uma config com seus metadados, como `last_modified_at`.
- **Provider de arquivo** para desenvolvimento local.
- **Keyspace notifications em Redis Cluster.**

Todos podem ser adicionados sem quebrar a API.

## Questões em aberto

Nenhuma no momento.
