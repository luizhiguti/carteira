# gen-fixture

Gera a fixture sintética usada nos testes. **Nenhum dado real.**

```bash
pip install -r requirements.txt
python gen.py     # monta a carteira fictícia e verifica as 10 invariantes
python mkpdf.py   # renderiza o PDF
cp visao360_sintetico_*.pdf ../../testdata/fixture-sintetica.pdf
```

`gen.py` falha alto se alguma invariante não fechar — a fixture só é válida se
o relatório fictício for internamente consistente, como o real.

## Limitação conhecida

Este PDF é gerado por ReportLab, não pelo gerador do BTG. Ele **não reproduz**
as idiossincrasias de emissão de texto do relatório real: fragmentação de
números, coordenadas exatas, montagem de célula de duas linhas. Serve para
testar o pipeline (seções, schemas, reconciliação), não a extração fina.

O teste de regressão de extração roda contra o PDF real, que não é versionado
e existe só na máquina do autor.
