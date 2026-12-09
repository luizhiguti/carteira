from decimal import Decimal as D, ROUND_HALF_UP
import json

def m(x): return D(str(x)).quantize(D("0.01"), rounding=ROUND_HALF_UP)

FX, FX_DATE = D("5.42"), "2026-03-10"
REF_DATE, PRICED_RV = "2026-03-12", "11/03/26"

# ---------------- Renda Variável: Ações ----------------
acoes = [
    ("PETR4",  300, "38.14"), ("VALE3",  150, "61.20"), ("ITSA4",  800, "10.55"),
    ("TAEE11", 120, "36.90"), ("SANB11",  90, "28.75"), ("BBSE3",  200, "39.60"),
    ("VIVT3",  110, "26.45"), ("RADL3",  180, "22.10"), ("TOTS3",  240, "33.85"),
    ("PSSA3",   70, "48.30"), ("ODPV3",  400, "12.65"), ("LEVE3",  130, "31.40"),
]
acoes = [(t, D(q), D(p), m(D(q)*D(p))) for t,q,p in acoes]
tot_acoes = m(sum(r[3] for r in acoes))

# ---------------- Renda Variável: FIIs ----------------
fiis = [
    ("MXRF11", 900, "10.28"), ("HGRU11",  45, "129.40"), ("VGHF11", 700, "8.94"),
    ("KNRI11",  60, "162.75"), ("XPLG11",  85, "101.30"), ("HSML11", 110, "88.55"),
]
fiis = [(t, D(q), D(p), m(D(q)*D(p))) for t,q,p in fiis]
tot_fiis = m(sum(r[3] for r in fiis))

# ---------------- Aluguel de Ações ----------------
# As 10 colunas de specs/001, na ordem impressa: ação, quantidade, posição,
# data da operação, data de vencimento, taxa ano %, valor de referência,
# valor de repasse, valor contratado (= quantidade x referência), resultado
# líquido. Só o resultado líquido entra no total de Renda Variável (H4).
aluguel = [
    ("PETR4", 300, "Doador", "10/03/26", "12/04/26", "0.05", "38.14", "0.05", "0.04"),
    ("ITSA4", 800, "Doador", "10/03/26", "12/04/26", "0.03", "10.55", "0.08", "0.07"),
]
aluguel = [(t, D(q), pos, dop, dv, D(tx), m(D(ref)), m(D(rep)), m(D(q)*D(ref)), m(D(rl)))
           for t, q, pos, dop, dv, tx, ref, rep, rl in aluguel]
tot_aluguel = m(sum(r[9] for r in aluguel))

mkt_rv = m(tot_acoes + tot_fiis + tot_aluguel)

# ---------------- Renda Fixa ----------------
cdb = [
    ("CDB", "BANCO MODAL S.A.",      "18/09/30", "13,20% a.a.", "1",    "2418.7715", "2371.42", "2418.77"),
    ("CDB", "BANCO BTG PACTUAL S A", "21/05/29", "CDI",         "9400", "0.0111",    "103.05",  "104.34"),
    ("CDB", "BANCO BTG PACTUAL S A", "14/08/29", "CDI",         "3150", "0.0109",    "33.86",   "34.34"),
]
cdb_rows = [(a,b,c,d,D(q),D(pr),m(D(sl)),m(D(sb))) for a,b,c,d,q,pr,sl,sb in cdb]
tot_cdb_liq = m(sum(r[6] for r in cdb_rows)); tot_cdb = m(sum(r[7] for r in cdb_rows))

td = [
    ("TESOURO DIRETO - NTNB-P", "BACEN-BANCO CENTRAL DO BRASIL - RJ", "15/08/45", "IPCA + 6,21%", "4.10",  "912.3500", "3740.64"),
    ("TESOURO DIRETO - NTN-B1", "BACEN-BANCO CENTRAL DO BRASIL - RJ", "15/05/55", "IPCA + 6,88%", "31.20", "184.2700", "5749.22"),
]
td_rows = [(p,e,v,tx,D(q),D(pr),m(D(s))) for p,e,v,tx,q,pr,s in td]
tot_ntnbp = td_rows[0][6]; tot_ntnb1 = td_rows[1][6]

# Renda fixa em outra instituição (Nubank): LCA e RDB têm o layout do CDB, e o
# título público vem numa tabela intitulada só com a série ("LTN"), sem o
# prefixo "TESOURO DIRETO - ". Cada tupla começa pelo título da tabela.
# LCA é isenta de IR: saldo líquido = saldo bruto.
rf_nu = [
    ("LCA", "LCA", "BANCO INTER S.A.", "20/07/28", "92,00% do CDI",  "2",    "1043.5120", "2087.02", "2087.02"),
    ("RDB", "RDB", "NU FINANCEIRA S.A. - SOCIEDADE DE CREDITO FINANCIAMENTO E INVESTIMENTO",
                                       "05/11/27", "100,00% do CDI", "650",  "1.0874",    "697.21",  "706.81"),
    ("LTN", "LTN", "BACEN-BANCO CENTRAL DO BRASIL - RJ", "01/01/29", "12,35% a.a.", "3.40", "742.1180", "2480.15", "2523.20"),
]
rf_nu_rows = [(t,a,b,c,d,D(q),D(pr),m(D(sl)),m(D(sb))) for t,a,b,c,d,q,pr,sl,sb in rf_nu]
tot_lca, tot_rdb, tot_ltn = (rf_nu_rows[i][8] for i in range(3))
mkt_rf = m(tot_cdb + tot_lca + tot_rdb + tot_ntnbp + tot_ntnb1 + tot_ltn)

# emissores
emis = {}
emis["BACEN-BANCO CENTRAL DO BRASIL - RJ"] = (3, m(tot_ntnbp + tot_ntnb1 + tot_ltn))
emis["BANCO MODAL S.A."] = (1, cdb_rows[0][7])
emis["BANCO BTG PACTUAL S A"] = (2, m(cdb_rows[1][7] + cdb_rows[2][7]))
emis["BANCO INTER S.A."] = (1, tot_lca)
emis["NU FINANCEIRA S.A. - SOCIEDADE DE CREDITO FINANCIAMENTO E INVESTIMENTO"] = (1, tot_rdb)

# ---------------- Fundos de Investimento (Nubank) ----------------
# Mercado "Fundos" no resumo, subtítulo "Fundos de Investimento" na carteira.
# Nome longo, quebrando em várias linhas na mesma célula, como no real.
fundos = [
    ("ALFA RESERVA FUNDO DE INVESTIMENTO RENDA FIXA REFERENCIADO DI CREDITO PRIVADO", "D+1",  "1.28", "1187.44", "1519.92"),
    ("BETA MULTIMERCADO FUNDO DE INVESTIMENTO EM COTAS",                             "D+30", "2.07", "415.10",  "859.26"),
]
fundos_rows = [(n,lq,D(p),D(q),m(D(sb))) for n,lq,p,q,sb in fundos]
mkt_fundos = m(sum(r[4] for r in fundos_rows))

# ---------------- Internacional ----------------
etf = [
    ("Total Stock Market ETF Vanguard",        "VTI",  "NYSE ARCA", "18.40", "1642.55", "1488.20", "27382.88", "30222.92"),
    ("Core MSCI Total Intl Stock ETF iShares", "IXUS", "NASDAQ",    "42.15", "402.18",  "371.05",  "15639.76", "16951.89"),
    ("US Treasury 20+ Year ETF iShares",       "TLT",  "NASDAQ",     "9.80", "494.62",  "533.40",   "5227.32",  "4847.28"),
    ("Health Care Select Sector SPDR",         "XLV",  "NYSE ARCA", "12.36", "731.05",  "688.92",   "8514.05",  "9035.78"),
    ("Gold Trust (ETF) iShares",               "IAU",  "NYSE ARCA",  "6.05", "441.83",  "398.16",   "2408.87",  "2673.07"),
]
etf_rows = [(n,t,x,D(q),D(p),D(pm),m(D(cb)),m(D(s))) for n,t,x,q,p,pm,cb,s in etf]
tot_etf = m(sum(r[7] for r in etf_rows))
cc_intl = m(D("6.31"))
inst_intl = m(tot_etf + cc_intl)

# ---------------- Cripto ----------------
cripto = [("XBT BITCOIN (XBT)", "0,03185400000000", "16204.90", "12885.63"),
          ("XET ETHEREUM (XET)", "0,412700000000",  "3109.55",  "3446.11")]
cripto_rows = [(n,q,m(D(vi)),m(D(sb))) for n,q,vi,sb in cripto]
mkt_cripto = m(sum(r[3] for r in cripto_rows))

# ---------------- Conta Corrente / Trânsito ----------------
# BTG Banking só tem saldo em conta e, como no real, nenhuma tabela na
# carteira: aparece apenas nos resumos (instituição e mercado Conta Corrente).
# O parser infere a conta corrente dela; H7 confere a inferência.
cc_btg_inv, cc_btg_bank = m(D("47.29")), m(D("8412.66"))
mkt_cc = m(cc_btg_inv + cc_btg_bank + cc_intl)
transito = m(D("318.40"))

# ---------------- Instituições ----------------
inst_btg_inv  = m(mkt_rv + tot_cdb + tot_ntnbp + tot_ntnb1 + mkt_cripto + cc_btg_inv + transito)
inst_btg_bank = cc_btg_bank
inst_nubank   = m(tot_lca + tot_rdb + tot_ltn + mkt_fundos)
total = m(inst_btg_inv + inst_btg_bank + inst_intl + inst_nubank)

# ---------------- Classes onshore ----------------
cls_pre  = m(cdb_rows[0][7] + tot_ltn)
cls_infl = m(tot_ntnbp + tot_ntnb1)
cls_pos  = m(cdb_rows[1][7] + cdb_rows[2][7] + tot_lca + tot_rdb + fundos_rows[0][4])
cls_mm   = fundos_rows[1][4]
cls_rv   = m(tot_acoes + tot_aluguel)
cls_alt  = m(tot_fiis + mkt_cripto)
tot_classes = m(cls_pre + cls_infl + cls_pos + cls_mm + cls_rv + cls_alt)

# ---------------- Liquidez Onshore ----------------
# Faixas de resgate das instituições onshore, com o trânsito numa faixa própria,
# como no real. Fecha com Σ(instituições onshore): invariante soft S1.
liquidez = [
    ("De 0 a 1 dias",       m(cc_btg_inv + cc_btg_bank + fundos_rows[0][4])),
    ("De 2 a 5 dias",       m(mkt_rv + mkt_cripto)),
    ("Até 30 dias",         fundos_rows[1][4]),
    ("1 ano a 5 anos",      m(tot_cdb + tot_lca + tot_rdb + tot_ltn)),
    ("Acima de 5 anos",     m(tot_ntnbp + tot_ntnb1)),
    ("Valores em Trânsito", transito),
]

# ================= VERIFICAÇÃO =================
TOL = D("0.05")
inst_onshore = m(inst_btg_inv + inst_btg_bank + inst_nubank)
cc_onshore   = m(cc_btg_inv + cc_btg_bank)
checks = [
 ("H1 Σ(mercados) = total", m(mkt_rv+tot_etf+mkt_cc+mkt_cripto+mkt_rf+mkt_fundos+transito), total),
 ("H2 Σ(instituições) = total", m(inst_btg_inv+inst_btg_bank+inst_intl+inst_nubank), total),
 ("H3 Σ(CDB,LCA,RDB)+Σ(TD) = Renda Fixa", m(tot_cdb+tot_lca+tot_rdb+tot_ntnbp+tot_ntnb1+tot_ltn), mkt_rf),
 ("H4 ações+FIIs+aluguel = Renda Variável", m(tot_acoes+tot_fiis+tot_aluguel), mkt_rv),
 ("H5 Σ(cripto) = CriptoAtivos", m(sum(r[3] for r in cripto_rows)), mkt_cripto),
 ("H6 Σ(ETF)+CC intl = BTG Internacional", m(tot_etf+cc_intl), inst_intl),
 ("H7 Σ(contas correntes, inferida incl.) = Conta Corrente", m(cc_btg_inv+cc_btg_bank+cc_intl), mkt_cc),
 ("H8 Σ(RF por emissor) = Renda Fixa", m(sum(v for _,v in emis.values())), mkt_rf),
 ("H9 Σ(classes) = inst.onshore − CC onshore − trânsito", tot_classes, m(inst_onshore-cc_onshore-transito)),
 ("H10 Σ(fundos) = Fundos", m(sum(r[4] for r in fundos_rows)), mkt_fundos),
 ("S1 Σ(liquidez onshore) = inst.onshore (soft)", m(sum(v for _,v in liquidez)), inst_onshore),
]
print(f"{'INVARIANTE':52} {'OBTIDO':>14} {'ESPERADO':>14}  ")
ok=True
for name,a,b in checks:
    good = abs(a-b) <= TOL
    ok = ok and good
    print(f"{name:52} {a:>14,} {b:>14,}  {'OK' if good else 'FALHA'}")
print()
print("TOTAL DO PATRIMÔNIO:", f"{total:,}")
print("TODAS AS INVARIANTES FECHAM" if ok else "!!! ALGUMA FALHOU")

json.dump({
 "total": str(total), "fx": str(FX), "fx_date": FX_DATE, "ref": REF_DATE,
 "mercados": {"Renda Variável": str(mkt_rv), "Internacional": str(tot_etf),
   "Conta Corrente": str(mkt_cc), "CriptoAtivos": str(mkt_cripto),
   "Renda Fixa": str(mkt_rf), "Fundos": str(mkt_fundos), "Valores em Trânsito": str(transito)},
 "instituicoes": {"BTG Investimentos": str(inst_btg_inv), "BTG Banking": str(inst_btg_bank),
   "BTG Internacional Investimentos": str(inst_intl), "Nubank": str(inst_nubank)},
 "classes": {"Pré-fixado": str(cls_pre), "Inflação": str(cls_infl), "Pós-fixado": str(cls_pos), "Multimercado": str(cls_mm),
   "Renda Variável": str(cls_rv), "Alternativo": str(cls_alt), "total": str(tot_classes)},
 "acoes": [[t,str(q),str(p),str(v)] for t,q,p,v in acoes], "tot_acoes": str(tot_acoes),
 "fiis": [[t,str(q),str(p),str(v)] for t,q,p,v in fiis], "tot_fiis": str(tot_fiis),
 "aluguel": [[str(c) for c in r] for r in aluguel], "tot_aluguel": str(tot_aluguel),
 "cdb": [[a,b,c,d,str(e),str(f),str(g),str(h)] for a,b,c,d,e,f,g,h in cdb_rows], "tot_cdb": str(tot_cdb),
 "td": [[a,b,c,d,str(e),str(f),str(g)] for a,b,c,d,e,f,g in td_rows],
 "rf_nubank": [[t,a,b,c,d,str(e),str(f),str(g),str(h)] for t,a,b,c,d,e,f,g,h in rf_nu_rows],
 "fundos": [[n,lq,str(p),str(q),str(sb)] for n,lq,p,q,sb in fundos_rows],
 "emissores": {k:[v[0],str(v[1])] for k,v in emis.items()},
 "liquidez": {k:str(v) for k,v in liquidez},
 "etf": [[a,b,c,str(d),str(e),str(f),str(g),str(h)] for a,b,c,d,e,f,g,h in etf_rows], "tot_etf": str(tot_etf),
 "cripto": [[a,b,str(c),str(d)] for a,b,c,d in cripto_rows],
 "cc": {"BTG Investimentos": str(cc_btg_inv), "BTG Banking": str(cc_btg_bank),
        "BTG Internacional Investimentos": str(cc_intl)},
 "cc_inferida": ["BTG Banking"],
}, open("dados.json","w"), ensure_ascii=False, indent=1)
