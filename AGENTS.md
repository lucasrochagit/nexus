# Nexus: instruções para agentes de IA

Remote configs guardadas no Redis, lidas por bibliotecas em Go e TypeScript (backend Node) e
gerenciadas por um dashboard em Flutter (Android, desktop e web).

## Leia antes de alterar qualquer coisa

1. [`docs/SPEC.md`](docs/SPEC.md): formato no Redis e protocolo de escrita.
2. [`docs/DESIGN.md`](docs/DESIGN.md): comportamento das bibliotecas e o motivo de cada decisão.
3. [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md): commits, branches, versões e testes.
4. [`docs/GO.md`](docs/GO.md): como a biblioteca Go funciona por dentro.

## Regras

- As decisões da SPEC e do DESIGN já foram discutidas com o autor. Se discordar de uma, proponha a
  mudança antes de implementar algo diferente.
- Se mudar o formato ou o comportamento, atualize a SPEC ou o DESIGN no mesmo PR.
- As bibliotecas em Go e TypeScript devem se comportar da mesma forma. As exceções estão
  documentadas na SPEC (§4), como o limite de inteiros do JavaScript.
- Não implemente itens de "Implementação futura" do DESIGN sem combinar antes.
- Não faça commit, push ou merge sem autorização do autor.
- Documentação em `docs/` e neste arquivo em português; README, código, comentários e commits em
  inglês.
- Se mudar como a biblioteca Go funciona por dentro, atualize o `docs/GO.md` no mesmo PR.
- Atualize o "Estado atual" abaixo no mesmo PR que concluir um item.

## Estado atual

- [x] Definição das bibliotecas (SPEC e DESIGN)
- [x] Go: validação de uma config, com os exemplos da SPEC §4.1 como testes
- [x] Go: interface `Provider` e provider local, no pacote `localprovider`
- [x] Go: leituras com log e fallback, nos modos `memory` e `direct`
- [x] Go: `Start`, `Close`, `Ready` e atualização por avisos
- [x] Go: provider de Redis, no pacote `redisprovider`
- [ ] TypeScript: mesmas etapas, com `node-redis`
- [ ] Dashboard: definição

### Pontos já conhecidos para o dashboard

- O Flutter web não abre conexão TCP, então não fala direto com o Redis. Será preciso uma API entre
  os dois.
- O dashboard deve alertar sobre inteiros acima de 2^53−1 (SPEC §4.2) e gravar inteiros sem casa
  decimal: em Dart, `jsonEncode(3000.0)` pode gerar `3000.0`.
