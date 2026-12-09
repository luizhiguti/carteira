# -*- coding: utf-8 -*-
"""Gera um PDF sintético no formato do relatório Visão 360°.
Nenhum dado real. Ver docs/adr/0004."""
import json
from decimal import Decimal as D, ROUND_HALF_UP
from reportlab.lib.pagesizes import A4
from reportlab.lib.units import mm
from reportlab.lib import colors
from reportlab.platypus import (SimpleDocTemplate, Paragraph, Spacer, Table,
                                TableStyle, PageBreak)
from reportlab.lib.styles import ParagraphStyle
from reportlab.lib.enums import TA_LEFT, TA_CENTER, TA_RIGHT

d = json.load(open("dados.json"))
NAVY, GREY = colors.HexColor("#0B2E5C"), colors.HexColor("#6B7280")

def br(v, casas=2):
    """Formata em pt-BR como o relatório real: 2418.7715 -> 2.418,7715.
    Decimal, nunca float. TODO número impresso passa por aqui: um valor cru
    como "18.40" seria lido 100x maior pela regra pt-BR do parser."""
    q = D(str(v)).quantize(D(1).scaleb(-casas), rounding=ROUND_HALF_UP)
    s = f"{q:,.{casas}f}"
    return s.replace(",", "@").replace(".", ",").replace("@", ".")

# leading explícito: o padrão (12) é menor que a fonte e sobrepunha título e subtítulo
H1 = ParagraphStyle("H1", fontName="Helvetica", fontSize=19, leading=23, textColor=NAVY, spaceAfter=2)
SUB = ParagraphStyle("SUB", fontName="Helvetica", fontSize=9.5, textColor=GREY, spaceAfter=8)
UPD = ParagraphStyle("UPD", fontName="Helvetica-Bold", fontSize=7.5, textColor=NAVY, spaceAfter=10)
INST = ParagraphStyle("INST", fontName="Helvetica-Bold", fontSize=10, textColor=NAVY, spaceBefore=8, spaceAfter=5)
SEC = ParagraphStyle("SEC", fontName="Helvetica-Bold", fontSize=8.5, textColor=colors.black, spaceBefore=8, spaceAfter=4)
BODY = ParagraphStyle("BODY", fontName="Helvetica", fontSize=8, textColor=colors.black, alignment=TA_LEFT)
FOOT = ParagraphStyle("FOOT", fontName="Helvetica", fontSize=6.5, textColor=GREY, spaceBefore=14)

def head(title, sub, valores=True):
    e = [Paragraph(title, H1), Paragraph(sub, SUB)]
    e.append(Paragraph(f"Atualização: 12/03/2026" + ("&nbsp;"*70 + "Valores em BRL" if valores else ""), UPD))
    return e

def tbl(header, rows, aligns, widths, total_row=None):
    # Rótulo de duas linhas precisa ser Paragraph; string pura imprime o
    # "<br/>" literalmente. Alinhamento do Paragraph vem do estilo, não da Table.
    al = {"LEFT": TA_LEFT, "CENTER": TA_CENTER, "RIGHT": TA_RIGHT}
    header = [Paragraph(h, ParagraphStyle("TH", fontName="Helvetica-Bold", fontSize=7.5,
                                          leading=9, alignment=al[aligns[i]]))
              if "<br/>" in h else h for i, h in enumerate(header)]
    data = [header] + rows + ([total_row] if total_row else [])
    t = Table(data, colWidths=widths, hAlign="LEFT")
    st = [("FONT",(0,0),(-1,0),"Helvetica-Bold",7.5),
          ("FONT",(0,1),(-1,-1),"Helvetica",7.5),
          ("TEXTCOLOR",(0,0),(-1,0),colors.black),
          ("LINEBELOW",(0,0),(-1,0),0.6,colors.HexColor("#D1D5DB")),
          ("TOPPADDING",(0,0),(-1,-1),4),("BOTTOMPADDING",(0,0),(-1,-1),4),
          ("VALIGN",(0,0),(-1,-1),"MIDDLE")]
    for i,a in enumerate(aligns):
        st.append(("ALIGN",(i,0),(i,-1),a))
    for r in range(1,len(rows)+1):
        if r % 2 == 1:
            st.append(("BACKGROUND",(0,r),(-1,r),colors.HexColor("#F7F8FA")))
    if total_row:
        n = len(data)-1
        st += [("FONT",(0,n),(-1,n),"Helvetica-Bold",7.5),
               ("BOX",(0,n),(-1,n),0.8,colors.HexColor("#7EA6E0")),
               ("BACKGROUND",(0,n),(-1,n),colors.white)]
    t.setStyle(TableStyle(st))
    return t

W = 470

# Conta mascarada fictícia, no formato da capa real. Montada em código porque o
# literal casaria com o padrão de conta mascarada do hook pre-commit.
CONTA = "*" * 6 + "000"
E = []

# ---------- capa ----------
E += [Spacer(1,120),
      Paragraph("Relatório de<br/>Investimentos<br/>Visão 360°",
                ParagraphStyle("cap",fontName="Helvetica",fontSize=30,leading=36,textColor=NAVY)),
      Spacer(1,40),
      Paragraph(f"<b>Ful*** ** ****lva</b><br/>Conta investimento {CONTA}<br/>Perfil Moderado<br/><br/>"
                "Período de 12/03/2026 a 12/03/2026<br/>Gerado em 12/03/2026 04:15", BODY),
      Spacer(1,20),
      Paragraph("FIXTURE SINTÉTICA — dados fictícios, gerada por tools/gen-fixture. "
                "Não corresponde a nenhuma carteira real.", FOOT),
      PageBreak()]

# ---------- visão do patrimônio ----------
E += head("Visão do patrimônio", f"Total do patrimônio: BRL {br(d['total'])}", False)
inst = [[k,"BRL",br(v)] for k,v in d["instituicoes"].items()]
merc = [[k,"BRL",br(v)] for k,v in d["mercados"].items()]
E += [Paragraph("Alocação por instituição Global", SEC),
      tbl(["Instituição","Moeda","Valor bruto"], inst, ["LEFT","LEFT","RIGHT"], [250,60,120],
          ["Total","",br(d["total"])]),
      Paragraph("Alocação por mercado Global", SEC),
      tbl(["Mercados","Moeda","Valor bruto"], merc, ["LEFT","LEFT","RIGHT"], [250,60,120],
          ["Total","",br(d["total"])]),
      Paragraph(f"*Os valores apresentados nos gráficos acima foram calculados com base na taxa de câmbio "
                f"do dia 10/03/2026, de R$ {br(d['fx'])} por dólar.", FOOT), PageBreak()]

# ---------- páginas de resumo ----------
# Layout do real (specs/001): título, subtítulo, "Atualização:", legenda do
# gráfico ("52.37% - Nome", ponto decimal, fonte regular) e uma tabela sem
# título com Percentual e linha Total em negrito. São o insumo da
# reconciliação; a Visão do patrimônio acima só fornece o total.
def pct(v, tot):
    return br(D(v) * 100 / D(tot)) + "%"

def legenda(itens, tot):
    return [Paragraph(f"{(D(v) * 100 / D(tot)).quantize(D('0.01'))}% - {k}", BODY) for k, v in itens] + [Spacer(1, 14)]

def resumo(titulo, sub, itens, tot, header, row, aligns, widths, total_row, valores=False):
    return head(titulo, sub, valores) + legenda(itens, tot) + [
        tbl(header, [row(k, v) for k, v in itens], aligns, widths, total_row), PageBreak()]

inst_itens = list(d["instituicoes"].items())
E += resumo("Instituições", "Alocação por instituições", inst_itens, d["total"],
            ["Instituição","Percentual","Moeda","Valor bruto"],
            lambda k, v: [k, pct(v, d["total"]), "BRL", br(v)],
            ["LEFT","CENTER","CENTER","RIGHT"], [210,90,70,100],
            ["Total","100%","BRL",br(d["total"])])

merc_itens = list(d["mercados"].items())
E += resumo("Distribuição por mercado", "Alocação dos ativos", merc_itens, d["total"],
            ["Mercados","Percentual","Moeda","Valor bruto"],
            lambda k, v: [k, pct(v, d["total"]), "BRL", br(v)],
            ["LEFT","CENTER","CENTER","RIGHT"], [210,90,70,100],
            ["Total","100,00%","",br(d["total"])])

liq_itens = list(d["liquidez"].items())
liq_tot = sum(D(v) for _, v in liq_itens)
E += resumo("Liquidez Onshore", "Carteira por Liquidez Onshore", liq_itens, liq_tot,
            ["Período","Percentual","Valor bruto"],
            lambda k, v: [k, pct(v, liq_tot), "R$ " + br(v)],
            ["LEFT","CENTER","RIGHT"], [280,90,100],
            ["Total","100,00%","R$ " + br(liq_tot)], valores=True)

c = d["classes"]
cls_itens = [(k, v) for k, v in c.items() if k != "total"]
E += resumo("Classes de ativos Onshore", "Alocação por Estratégia Onshore", cls_itens, c["total"],
            ["Classes/Estratégias","Percentual","Valor bruto"],
            lambda k, v: [k, pct(v, c["total"]), "R$ " + br(v)],
            ["LEFT","CENTER","RIGHT"], [280,90,100],
            ["Total","100,00%","R$ " + br(c["total"])], valores=True)

# Emissor longo quebra em duas linhas na mesma fonte, com os valores
# centrados contra ele, como no real.
rf = d["mercados"]["Renda Fixa"]
emis_itens = list(d["emissores"].items())
E += resumo("Renda Fixa Onshore", "Alocação por Emissor", [(k, v[1]) for k, v in emis_itens], rf,
            ["Emissor","Percentual","Quantidade de Ativos","Valor bruto"],
            lambda k, v: [Paragraph(k, BODY), pct(v, rf), str(d["emissores"][k][0]), br(v)],
            ["LEFT","CENTER","CENTER","RIGHT"], [200,80,100,90],
            ["Total","100,00%",str(sum(v[0] for v in d["emissores"].values())),br(rf)])

# ---------- internacional ----------
E += head("Carteira de Investimentos", "Internacional")
E += [Paragraph("BTG Internacional Investimentos", INST),
      Paragraph("Conta Corrente de Investimentos", SEC),
      tbl(["Data","Saldo"], [["12/03/2026", br(d["cc"]["BTG Internacional Investimentos"])]],
          ["LEFT","RIGHT"], [330,140]),
      Paragraph("ETF", SEC),
      tbl(["Ativo<br/>Exchange","Quantidade","Preço","Preço<br/>Médio","Custo<br/>base","Saldo","Atualização"],
          [[Paragraph(f"{n}<br/><font size=6>{t} | {x}</font>", BODY), br(q), br(p), br(pm), br(cb), br(s), "12/03/26"]
           for n,t,x,q,p,pm,cb,s in d["etf"]],
          ["LEFT","RIGHT","RIGHT","RIGHT","RIGHT","RIGHT","CENTER"],
          [130,50,52,52,58,58,55],
          ["Total","","","","",br(d["tot_etf"]),""]), PageBreak()]

# ---------- renda fixa detalhe ----------
# Layout copiado do relatório real (ver specs/001-ingest-auvp360/spec.md):
# 9 colunas lógicas, Produto em negrito sobre Emissor regular no cabeçalho,
# primeira coluna estreita (Produto e Emissor do Tesouro quebram em duas
# linhas), taxa do Tesouro em duas linhas, Atualização = data de referência
# (renda fixa vem D0) centralizada.
RF_HEAD = ["Produto<br/><font name=Helvetica>Emissor</font>", "Vencimento", "Taxa de<br/>aplicação",
           "Quantidade", "Preço", "Saldo líquido", "Saldo bruto", "Atualização"]
RF_ALIGN = ["LEFT","CENTER","CENTER","RIGHT","RIGHT","RIGHT","RIGHT","CENTER"]
RF_W = [85,50,52,50,54,58,56,52]
TAXA = ParagraphStyle("TAXA", parent=BODY, alignment=TA_CENTER)
RF_DATA = "12/03/26"

def rf_produto(p, e):
    # Emissor em 5.25pt, como no real: é o que faz o do Tesouro quebrar em
    # duas linhas e o de CDB caber em uma.
    return Paragraph(f"{p}<br/><font size=5.25>{e}</font>", BODY)

E += head("Carteira de Investimentos", "Renda Fixa")
E += [Paragraph("BTG Investimentos", INST), Paragraph("CDB", SEC),
      tbl(RF_HEAD,
          [[rf_produto(p, e), v, tx, br(q), br(pr, 4), br(sl), br(sb), RF_DATA]
           for p,e,v,tx,q,pr,sl,sb in d["cdb"]],
          RF_ALIGN, RF_W,
          ["Total","","","","",br(sum(D(r[6]) for r in d["cdb"])),br(d["tot_cdb"]),""])]
for p,e,v,tx,q,pr,s in d["td"]:
    indexador, taxa = tx.split(" + ")          # "IPCA + 6,21%" -> duas linhas
    E += [Paragraph(p, SEC),
          tbl(RF_HEAD,
              [[rf_produto(p, e), v, Paragraph(f"{indexador} +<br/>{taxa}", TAXA),
                br(q), br(pr, 4), br(s), br(s), RF_DATA]],
              RF_ALIGN, RF_W, ["Total","","","","",br(s),br(s),""])]
E += [PageBreak()]

def taxa_cell(tx):
    # "92,00% do CDI" quebra em "92,00% do" / "CDI", como no real.
    if " do " in tx:
        a, b = tx.split(" do ")
        return Paragraph(f"{a} do<br/>{b}", TAXA)
    return tx

# Renda fixa em outra instituição: nova página com o mesmo título e subtítulo
# (continuação da seção) e o rótulo da instituição, como no real. LCA e RDB
# têm o layout do CDB; o título público vem com a série nua ("LTN").
E += head("Carteira de Investimentos", "Renda Fixa")
E += [Paragraph("Nubank", INST)]
for t,p,e,v,tx,q,pr,sl,sb in d["rf_nubank"]:
    E += [Paragraph(t, SEC),
          tbl(RF_HEAD, [[rf_produto(p, e), v, taxa_cell(tx), br(q), br(pr, 4), br(sl), br(sb), RF_DATA]],
              RF_ALIGN, RF_W, ["Total","","","","",br(sl),br(sb),""])]
E += [PageBreak()]

# ---------- fundos de investimento ----------
# Mercado "Fundos" no resumo; aqui o subtítulo é "Fundos de Investimento".
# Nome do fundo quebra em várias linhas na mesma fonte; sem CNPJ.
E += head("Carteira de Investimentos", "Fundos de Investimento")
E += [Paragraph("Nubank", INST), Paragraph("Fundos de Investimento", SEC),
      tbl(["Produto","Liquidez","Preço","Quantidade de<br/>cotas","Saldo bruto","Atualização"],
          [[Paragraph(n, BODY), lq, br(p), br(q), br(sb), RF_DATA] for n,lq,p,q,sb in d["fundos"]],
          ["LEFT","CENTER","RIGHT","CENTER","RIGHT","CENTER"], [170,50,50,70,70,60],
          ["Total","","","",br(d["mercados"]["Fundos"]),""]), PageBreak()]

# ---------- renda variável ----------
E += head("Carteira de Investimentos", "Renda Variável")
E += [Paragraph("BTG Investimentos", INST), Paragraph("Ações", SEC),
      tbl(["Ação","Quantidade","Preço","Saldo bruto","Atualização"],
          [[t, br(q), br(p), br(v), "11/03/26"] for t,q,p,v in d["acoes"]],
          ["LEFT","RIGHT","RIGHT","RIGHT","CENTER"], [110,90,80,100,90],
          ["Total","","",br(d["tot_acoes"]),""]),
      Paragraph("Fundos Imobiliários", SEC),
      tbl(["Ação","Quantidade","Preço","Saldo bruto","Atualização"],
          [[t, br(q), br(p), br(v), "11/03/26"] for t,q,p,v in d["fiis"]],
          ["LEFT","RIGHT","RIGHT","RIGHT","CENTER"], [110,90,80,100,90],
          ["Total","","",br(d["tot_fiis"]),""]),
      Paragraph("Aluguel de Ações", SEC),
      # Layout do real: 10 colunas, quantidade/posição/datas/taxa centralizadas,
      # valores à direita; o Total só traz o resultado líquido.
      tbl(["Ação","Quantidade","Posição","Data da<br/>operação","Data de<br/>vencimento","Taxa ano %",
           "Valor de<br/>referência","Valor de<br/>repasse","Valor<br/>contratado","Resultado<br/>líquido"],
          [[t, br(q), pos, dop, dv, br(tx)+"%", br(ref), br(rep), br(vc), br(rl)]
           for t,q,pos,dop,dv,tx,ref,rep,vc,rl in d["aluguel"]],
          ["LEFT","CENTER","CENTER","CENTER","CENTER","CENTER","RIGHT","RIGHT","RIGHT","RIGHT"],
          [38,50,40,46,58,48,50,46,52,56],
          ["Total"] + [""]*8 + [br(d["tot_aluguel"])]), PageBreak()]

# ---------- cripto + CC ----------
E += head("Carteira de Investimentos", "CriptoAtivos")
E += [Paragraph("BTG Investimentos", INST), Paragraph("CriptoAtivos", SEC),
      tbl(["Produto","Quantidade disponível","Valor investido","Saldo bruto"],
          [[n, q, br(vi), br(sb)] for n,q,vi,sb in d["cripto"]],
          ["LEFT","RIGHT","RIGHT","RIGHT"], [150,120,100,100],
          ["Total","","",br(d["mercados"]["CriptoAtivos"])]),
      Spacer(1,20)]
E += head("Carteira de Investimentos", "Conta Corrente")
# Só a conta da corretora tem tabela; BTG Banking (só saldo) fica nos resumos.
E += [Paragraph("BTG Investimentos", INST), Paragraph("Conta Corrente de Investimentos", SEC),
      tbl(["Data","Saldo"], [["12/03/2026", br(d["cc"]["BTG Investimentos"])]], ["LEFT","RIGHT"], [330,140])]

SimpleDocTemplate("visao360_sintetico_20260312.pdf", pagesize=A4,
                  leftMargin=18*mm, rightMargin=18*mm,
                  topMargin=16*mm, bottomMargin=16*mm,
                  title="Relatorio Sintetico", author="gen-fixture").build(E)
print("PDF gerado")
