# Como contribuir

## Antes de começar

- [`SPEC.md`](SPEC.md): formato no Redis. É o contrato entre as bibliotecas e o dashboard.
- [`DESIGN.md`](DESIGN.md): comportamento das bibliotecas e o motivo de cada decisão.

Uma mudança no formato ou no comportamento atualiza a `SPEC.md` ou o `DESIGN.md` **no mesmo PR**.

## Commits

Os commits seguem o [Conventional Commits](https://www.conventionalcommits.org/), em inglês, com o
verbo no imperativo e sem ponto final:

```
<tipo>(<escopo>): <descrição>
```

| Tipo | Quando usar |
|---|---|
| `feat` | Funcionalidade nova |
| `fix` | Correção de um erro |
| `docs` | Só documentação |
| `test` | Só testes |
| `refactor` | Mudança de código que não altera o comportamento |
| `perf` | Melhoria de desempenho |
| `build`, `ci` | Dependências, build ou integração contínua |
| `chore` | Manutenção que não se encaixa nos demais |

| Escopo | Parte do projeto |
|---|---|
| `go` | Biblioteca Go |
| `ts` | Biblioteca TypeScript |
| `dashboard` | Dashboard em Flutter |
| (sem escopo) | Algo comum ao repositório, como a documentação |

Uma mudança que quebra a compatibilidade leva `!` antes dos dois-pontos e um rodapé
`BREAKING CHANGE:` explicando o que muda para quem usa.

Exemplos:

```
feat(go): add local provider
fix(ts): keep last value when reload fails
docs: clarify integer limit in the spec
feat(go)!: rename provider interface
```

Cada commit trata de um assunto só.

## Branches

O nome segue `<tipo>/<descrição-curta>`, em inglês: `feat/go-core`, `fix/ts-reconnect`,
`docs/spec-examples`. A branch trata só do que o nome diz e chega à `main` por PR.

## Versões

Cada parte tem sua própria versão, conforme o [SemVer](https://semver.org/lang/pt-BR/). O tipo do
commit indica o que muda:

| Commit | A partir da 1.0.0 | Antes da 1.0.0 |
|---|---|---|
| `fix`, `perf` | 1.0.0 → 1.0.1 | 0.1.0 → 0.1.1 |
| `feat` | 1.0.0 → 1.1.0 | 0.1.0 → 0.2.0 |
| Com `!` | 1.0.0 → 2.0.0 | 0.1.0 → 0.2.0 |
| Demais | Não muda | Não muda |

As tags levam o nome da parte: `go/v0.1.0`, `ts/v0.1.0`, `dashboard/v0.1.0`. No caso do Go, o
prefixo é obrigatório, porque o módulo fica na subpasta `go/`.

As bibliotecas ficam em `0.x` até o dashboard existir e o contrato da `SPEC.md` ser validado de
ponta a ponta.

## Estilo do código

- Prefira a solução mais simples. Só acrescente complexidade se ela resolver um problema real.
- Em Go, junte strings com `fmt.Sprintf`, e não com o operador `+`.

## Comentários no código

Os comentários explicam só o próprio código e se bastam. Não citam arquivos de `docs/`: se uma
regra for necessária para entender o trecho, ela é explicada ali mesmo.

## Testes

Código novo vem com testes. Os casos de validação de
[`testdata/configs.json`](../testdata/configs.json) são obrigatórios nas duas bibliotecas; o
campo `valid_in` diz em quais delas a config é válida.

Biblioteca Go:

```
cd go
go vet ./...
go test -race ./...
```

Os testes do `redisprovider` precisam de um Redis e são pulados sem ele. Use um só para testes, porque
eles gravam chaves com o prefixo `nexus-test` e derrubam conexões:

```
docker run --rm -p 6379:6379 redis redis-server --notify-keyspace-events Kgh
```

O endereço vai na variável de ambiente `NEXUS_TEST_REDIS_URL` (por exemplo,
`redis://localhost:6379`).

Os testes em Go usam o `assert` do [testify](https://github.com/stretchr/testify). Cada função
testada tem uma função `Test`, com um subteste por comportamento, descrito por `Should ...`:

```go
func TestValidName(t *testing.T) {
	t.Run("Should return true if name is valid", func(t *testing.T) {
		assert.True(t, validName("checkout-api"))
	})
	t.Run("Should return false if name is invalid", func(t *testing.T) {
		assert.False(t, validName("a:b"))
	})
}
```

Os comandos da biblioteca TypeScript e do dashboard entram aqui quando eles forem criados.
