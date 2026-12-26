# DANFSe: go-danfse-v2 v1.0.0 e os leiautes v1.01 e v1.02 da NFS-e

Levantado em 26/12/2026 no commit `d38d7ec` (go-danfse-v2 v1.0.0).

Responde: o que muda no DANFSe com a v1.0.0 da biblioteca, e por que o adaptador do Nanci precisa de um contorno para notas do leiaute v1.01.

Todas as fontes foram consultadas em 26/12/2026. Afirmações marcadas "(relato de terceiros)" vêm só da documentação da biblioteca, sem conferência no texto oficial.

Fontes usadas:

- [A] Página "Documentação atual" do portal da NFS-e: https://www.gov.br/nfse/pt-br/biblioteca/documentacao-tecnica/documentacao-atual .
- [B] Esquemas XSD v1.02, pacote `esquemas-xsd-v1.02-20261208.zip`, baixado de [A] (`.../documentacao-atual/esquemas-xsd-v1.02-20261208.zip/@@download/file`). Arquivo lido: `1.02/tiposComplexos_v1.02.xsd`.
- [C] Esquemas XSD v1.01, pacote de 09/02/2026, guardado em `references/Documentação Técnica (Homologação testes)/nfse-esquemas_xsd-prodrest-v1-01-20260209/`. Arquivo lido: `1.01/tiposComplexos_v1.01.xsd`. A página [A] lista o mesmo pacote como `esquemas-xsd-v1.01-20260209.zip`.
- [D] go-danfse-v2, tag v1.0.0 (publicada em 26/12/2026): https://github.com/wevertonj/go-danfse-v2/tree/v1.0.0 . Notas das versões: https://github.com/wevertonj/go-danfse-v2/releases/tag/v0.2.0 e https://github.com/wevertonj/go-danfse-v2/releases/tag/v1.0.0 .

## Os dois leiautes em produção

Fonte: [A].

- A página diz: "Atualmente, encontram-se em operação, de forma paralela, dois endpoints de Produção para emissão pela Sefin Nacional e compartilhamento com o ADN: versões 1.01 (NT004+NT007) e 1.02 (NT009) do layout."
- Então notas do leiaute v1.01 seguem sendo emitidas, e o Nanci pode recebê-las pelo ADN.

## Elementos que repetem em cada leiaute

Fonte: [B] e [C], pelos elementos de `tiposComplexos` com `maxOccurs` maior que 1.

| Leiaute | Elementos |
|---|---|
| v1.01 [C] | `xItemPed` (99), `docDedRed` (1000), `refNFSe` (99), `documentos` de `gReeRepRes` (1000, linha 2410) |
| v1.02 [B] | `gAjusteBCLocImoveis` (10), `xItemPed` (99), `docAjusteBC` (1000), `bensMoveis` (1000), `refNFSe` (99), `gUnidImob` (99), `gCobranca` (20), `gDesconto` (10), `gDetCobranca` (20) |

- No v1.01, `infDPS/IBSCBS/valores/gReeRepRes` lista os documentos de reembolso, repasse e ressarcimento (`TCRTCInfoReeRepRes`).
- No v1.02 o grupo `gReeRepRes` não existe: o `valores` do IBSCBS (`TCRTCInfoValoresIBSCBS`) tem só `trib`. O único `documentos` que resta (tipo `TCListaDocAjusteBC`, linha 1936) não repete.

## A biblioteca na v1.0.0

Fonte: [D], pelo código da tag e pelas notas das versões.

- O código da v1.0.0 é o da v0.2.0; a v1 só fixa o versionamento semântico da API.
- O DANFSe segue a NT 008/2026 v1.03.01, de 15/12/2026, com o DANFSe Padrão v2.1 e o DANFSe Especial v1.0, escolhido quando `cTribNac` começa por 99 (relato de terceiros: a NT não foi aberta).
- A v0.1.0 imprimia `tribISSQN`, `regEspTrib` e `tpRetPisCofins` com a descrição errada. Um DANFSe exportado pelo Nanci antes do commit `f7e3acb` deve ser exportado de novo.
- `Render` passou a ser `Render(xmlData []byte, eventos ...[]byte)`. Com os XMLs dos eventos registrados, carimba `CANCELADA` ou `SUBSTITUÍDA`; um tipo de evento que a biblioteca não conhece é erro (`docs/api.md`, "Eventos e marca d'água"). O Nanci não passa eventos.
- O XML é recusado por estrutura: raiz ou namespace errado, DTD, chave de acesso fora dos 50 caracteres, e elemento repetido que não esteja na lista de `isRepeatable` (`xmlguard.go`). A lista tem os nove elementos do v1.02 da tabela acima e `docDedRed`, do leiaute anterior. `documentos` não está nela.
- A biblioteca só importa a biblioteca padrão sem disco nem rede, `gopdf` e `go-qrcode` (arquivos que não são de teste).

## O que foi conferido no Nanci

- Os 57 XMLs de NFS-e do banco local de quem levantou geram PDF na v0.1.0 e na v1.0.0, sem recusa.
- Uma variação de `mock_danfse.xml` com dois `<documentos>` em `gReeRepRes` gera PDF na v0.1.0 e é recusada na v1.0.0: "pdf: XML da NFS-e com o elemento 'documentos' repetido na linha N, dentro de 'gReeRepRes'; o leiaute aceita só um: remova o excedente".
- Um PDF recusado derruba o ZIP inteiro da competência: `writeZIP` devolve o primeiro erro (`internal/report/zip.go`).
- O contorno está em `keepFirstDocumentos` (`internal/danfse/godanfsev2/renderer.go`): entrega à biblioteca só o primeiro `<documentos>` de `gReeRepRes`. A biblioteca não lê nenhum campo do grupo, então o PDF não muda. `TestLibraryRefusesRepeatedDocumentos` falha quando a biblioteca aceitar a repetição, e aí o contorno sai.

## Issue para o upstream

Ainda não aberta em 26/12/2026 (as issues #1 e #2 do repositório tratam de outros assuntos e estão fechadas). Texto:

````markdown
Título: Render recusa NFS-e do leiaute v1.01 com mais de um `documentos` em `gReeRepRes`

A v1.0.0 recusa uma NFS-e do leiaute v1.01 que tem mais de um
`<documentos>` em `infDPS/IBSCBS/valores/gReeRepRes`. A v0.1.0 gerava
o PDF.

No v1.01 a repetição é válida: em `tiposComplexos_v1.01.xsd`, o tipo
`TCRTCInfoReeRepRes` declara `documentos` com `maxOccurs="1000"`. O
grupo saiu no v1.02, e a lista de `isRepeatable` (`xmlguard.go`) cobre
os repetíveis do v1.02 mais `docDedRed`, do leiaute anterior. Os dois
leiautes seguem em produção em paralelo, segundo a página de
documentação atual do portal (lida em 26/12/2026):
https://www.gov.br/nfse/pt-br/biblioteca/documentacao-tecnica/documentacao-atual

## Como reproduzir

Em `testdata/mock_danfse.xml`, antes de `</infDPS>`, inclua:

```xml
<IBSCBS><valores><gReeRepRes>
  <documentos><dtEmiDoc>2026-04-01</dtEmiDoc><vlrReeRepRes>100.00</vlrReeRepRes></documentos>
  <documentos><dtEmiDoc>2026-04-02</dtEmiDoc><vlrReeRepRes>50.00</vlrReeRepRes></documentos>
</gReeRepRes></valores></IBSCBS>
```

`Render` devolve:

```text
pdf: XML da NFS-e com o elemento 'documentos' repetido na linha N,
dentro de 'gReeRepRes'; o leiaute aceita só um: remova o excedente
```

## Esperado

O PDF é gerado, como acontece com `docDedRed`, que também é uma lista
do leiaute anterior.
````

## Não encontrado

- O texto das NT 004, 007, 008 e 009 de 2026: nenhuma foi aberta. O que se diz delas aqui vem de [A] e de [D].
- Até quando o endpoint do leiaute v1.01 fica em produção.
- Uma NFS-e real com mais de um `documentos` em `gReeRepRes`: nenhuma das 57 do banco local tem.
- Outras diferenças do v1.01 para o v1.02 que a biblioteca possa recusar. Só foram comparados os elementos que repetem.
