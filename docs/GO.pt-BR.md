# Como a biblioteca Go funciona

*Read in English: [`GO.md`](GO.md).*

Este guia explica o que acontece por dentro da biblioteca, passo a passo. É para quem vai manter o
código ou quer entender o que está usando. Para aprender a usar, comece pelo
[`README.md` da biblioteca](../go/README.md).

Não é preciso conhecer concorrência em Go: os conceitos aparecem explicados, com o equivalente em
Node.js.

## A ideia

Ir ao Redis a cada leitura seria lento, e a aplicação pararia junto com ele. Por isso, a biblioteca
**mantém uma cópia das configs na memória**. As leituras olham só a cópia, e uma parte separada cuida
de mantê-la igual ao Redis:

```
                 copia                          lê
   ┌───────┐  ───────────►  ┌───────────┐  ◄───────────  ┌───────────┐
   │ Redis │                │  memória  │                │ aplicação │
   └───────┘  ───────────►  └───────────┘                └───────────┘
               "mudou!"
```

Isso vale para o modo `memory`, que é o padrão. No modo `direct` não há cópia: cada leitura vai ao
Redis.

## Um dia na vida de uma config

| Horário | O que acontece | Função |
|---|---|---|
| 10:00:00 | A aplicação sobe, e as configs são copiadas para a memória | `Start` |
| 10:00:01 | `GetInt("max_items", 10)` lê `50` da memória | `GetInt` |
| 10:05:00 | Alguém muda `max_items` para `80`, e o Redis avisa | `onChange` |
| 10:05:00 | A biblioteca copia tudo de novo | `update` |
| 10:05:01 | `GetInt` lê `80` | `GetInt` |
| 10:10:00 | O Redis cai. `GetInt` continua lendo `80` | `GetInt` |
| 10:12:00 | O Redis volta. A conexão é refeita, e a biblioteca copia tudo de novo | `onChange` e `update` |
| 10:20:00 | A aplicação encerra | `Close` |

## Onde fica cada coisa

| Arquivo | Responsabilidade |
|---|---|
| `client.go` | O `Client`, a cópia em memória e a busca de uma config |
| `options.go` | As opções, a validação delas e os valores padrão |
| `reader.go` | `GetBool`, `GetInt`... e a decisão de usar o fallback |
| `sync.go` | Manter a cópia atualizada: `Start`, `Close` e o laço de atualização |
| `provider.go` | O contrato que um provider precisa cumprir |
| `internal/config` | Entender o JSON de uma config e conferir se é válido |
| `internal/fallbacklog` | Registrar os fallbacks sem repetir o mesmo log o tempo todo |
| `redisprovider` | Buscar as configs no Redis |
| `localprovider` | Entregar configs escritas no código, para testes |

## A cópia em memória

Fica no campo `configs` do `Client`, que é um map dentro de outro: primeiro o grupo, depois o nome da
config.

```
checkout-api → { max_items: 50, new_checkout_flow: true }
global       → { maintenance: false }
payments     → { max_installments: 6 }
```

Um **grupo** é um namespace ou um scope. Só entram aqui os grupos que a aplicação pode ler: o namespace
dela, o `global` e os scopes declarados. É assim que a biblioteca sabe que um scope não foi declarado:
ele não está no map.

### Por que existe um mutex

No Node.js, seu código roda em uma linha de execução só. Em Go, várias partes rodam **ao mesmo tempo**:
uma requisição pode ler `max_items` no instante em que a biblioteca troca os valores. Ler e escrever em
um map ao mesmo tempo pode derrubar o programa.

O mutex (`mu`) é uma trava que faz um esperar o outro:

```go
c.mu.Lock()                // ninguém lê enquanto os valores são trocados
c.configs[group] = configs
c.mu.Unlock()
```

Ele é um `RWMutex`: várias leituras podem acontecer juntas, e só a troca precisa de exclusividade.

O map novo é montado à parte e só então substitui o antigo. Por isso, ninguém lê um grupo pela metade.

## O que acontece em uma leitura

Seguindo `client.GetInt(ctx, "max_items", 10)`:

1. **`GetInt`** (`reader.go`) chama o `read`, dizendo que espera um inteiro.
2. **`read`** pede a config ao `find`.
3. **`find`** (`client.go`) procura na memória ou, no modo `direct`, no provider.
4. **Se achou e o tipo combina**, o valor é devolvido.
5. **Se algo deu errado**, o `read` registra o motivo no log e devolve o fallback, `10`.

O passo 5 está em um lugar só, então todos os métodos se comportam igual. É por isso que uma leitura
nunca devolve erro.

## Como a cópia se mantém atualizada

É o trabalho do `sync.go`. São poucas funções:

- **`Start`** faz a primeira cópia e liga o `keepUpdated` em segundo plano.
- **`update`** pede para ser avisado das mudanças e copia todos os grupos. É a única que busca dados.
- **`keepUpdated`** é um laço que decide *quando* chamar o `update` de novo.
- **`onChange`** é chamada pelo provider quando algo muda. Só acorda o laço.
- **`Close`** encerra o laço.

### O laço

É a parte principal. Resumida, ela é isto:

```go
for {
	select {
	case <-ctx.Done(): // Close foi chamado
		return
	case <-timer: // o tempo acabou
	case <-c.changed: // o provider avisou uma mudança
	}
	err = c.update(ctx)
}
```

O `select` deixa o laço **parado**, sem gastar processamento, até chegar um dos três sinais. Em
JavaScript, seria algo como:

```js
while (true) {
  const motivo = await Promise.race([fechou, tempoAcabou, mudou]);
  if (motivo === "fechou") return;
  await update();
}
```

O `timer` depende da última cópia:

| A última cópia | O laço espera |
|---|---|
| Deu certo, e o `RefreshInterval` está ligado | O intervalo configurado |
| Deu certo, e o `RefreshInterval` está desligado | Só um aviso, sem limite de tempo |
| Falhou | 10 segundos, para tentar de novo |

### Se a cópia falhar

Os valores antigos **não são apagados**. A cópia nova só substitui a antiga depois de chegar inteira,
então uma falha não muda nada na memória.

### Se chegarem muitos avisos

O canal `changed` guarda no máximo um sinal. Se dez avisos chegarem durante uma cópia, sobra um, e a
biblioteca faz só mais uma ao terminar. Uma basta, porque o `update` copia tudo.

## Os conceitos de Go usados aqui

| Em Go | O que faz | Parecido em Node.js |
|---|---|---|
| Goroutine (`background.Go`) | Roda algo em paralelo | Chamar uma função `async` sem `await` |
| Canal (`chan`) | Passa um sinal de uma parte para outra | `EventEmitter` |
| `select` | Espera o primeiro de vários sinais | `Promise.race` |
| `context` com `cancel` | Manda parar | `AbortController` |
| `context` com prazo | Desiste depois de um tempo | `AbortSignal.timeout` |
| `background.Wait` | Espera terminar | `await` |
| `Mutex` | Só um por vez mexe em um dado | Não costuma ser preciso |

Três trechos que costumam causar estranheza:

- **`<-c.changed`** lê um sinal do canal, e espera se não houver nenhum. **`c.changed <- struct{}{}`**
  envia um. O `struct{}{}` é um valor vazio: só importa que o sinal chegou.
- **`provider.(Subscriber)`** pergunta se o provider tem o método `Subscribe`. É assim que a biblioteca
  descobre o que ele sabe fazer.
- **Um canal `nil` nunca dá sinal.** O laço usa isso para "desligar" o `timer` quando não há o que
  esperar.

## O provider de Redis

Cada grupo é um Hash no Redis, e cada config é um campo dele.

| Método | No Redis |
|---|---|
| `Get` | `HGET`: uma config |
| `GetAll` | `HGETALL`: o grupo inteiro |
| `Subscribe` | `PSUBSCRIBE`: pede para ser avisado |

O `Subscribe` escuta dois avisos por grupo:

1. **O do dashboard**, no canal `:changed`, enviado depois de gravar uma config.
2. **O do próprio Redis** (keyspace notifications), que percebe também edições manuais. Precisa ser
   ligado no servidor.

Uma mudança pode gerar os dois. O pior que acontece é copiar duas vezes, com o mesmo resultado.

Quando a conexão cai e volta, o `go-redis` se inscreve de novo sozinho. Essa nova inscrição também conta
como aviso, então a biblioteca copia tudo e pega o que mudou durante a queda.

## Perguntas comuns

**Mudei um valor direto no Redis, e a aplicação não viu.**
Editar a config não avisa ninguém. Publique no canal `:changed`, ligue as keyspace notifications ou use
o `RefreshInterval`.

**O Redis reiniciou, e tudo virou fallback.**
Provavelmente ele voltou vazio. Para a biblioteca, é como se as configs tivessem sido apagadas. Ligue a
persistência do Redis.

**A config existe, mas recebo o fallback.**
Veja o log: ele diz o motivo. Os mais comuns são o tipo diferente do pedido, o scope não declarado e o
JSON inválido. No modo `memory`, uma config inválida aparece duas vezes: `invalid config ignored` na
cópia e `config not found` na leitura.

**Por que o `ctx` é obrigatório se a leitura é da memória?**
Para que trocar para o modo `direct` seja só mudar uma opção, sem mexer no código que lê.
