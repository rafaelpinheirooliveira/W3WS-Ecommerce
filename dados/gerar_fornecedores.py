#!/usr/bin/env python3
"""
Gera os dados dos dois fornecedores fictícios a partir do Open Food Facts (OFF).

Saídas (na mesma pasta do script):
  fornecedor_a.csv   CSV estilo distribuidor PT (';', vírgula decimal, ISO-8859-1)
  fornecedor_b.xml   Feed XML estruturado (códigos, unidades separadas, preço sem IVA)
  gabarito.csv       Pares corretos ref_interna <-> id (SÓ para validar a reconciliação;
                     não deve ser lido pelo sistema)

Uso:
  python gerar_fornecedores.py --categoria milks --n 200
  python gerar_fornecedores.py --categoria milks --usar-cache   # reutiliza off_raw.json
  python gerar_fornecedores.py --categoria milks --n 100 --pais todos  # sem filtro de país, pedido mais leve

Os dados de origem vêm do Open Food Facts (licença ODbL: citar a fonte na documentação).
Os preços, stock e IVA são SIMULADOS (o OFF não tem preços); fica registado no gabarito
e na documentação do trabalho.
"""
import argparse
import csv
import json
import random
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import xml.etree.ElementTree as ET
from pathlib import Path

AQUI = Path(__file__).resolve().parent
SEED = 42  # semente fixa: o script gera sempre os mesmos ficheiros

# Para cada categoria OFF: caminho em texto (Fornecedor A), código interno (Fornecedor B)
# e IVA ilustrativo. Valores de IVA a confirmar antes de os citarem na documentação.
CATEGORIAS = {
    "milks": ("Mercearia > Laticínios > Leite", "DAI-02", 6),
    "yogurts": ("Frescos > Laticínios > Iogurtes", "DAI-04", 6),
    "orange-juices": ("Bebidas > Sumos > Laranja", "BEV-05", 13),
}

FRACAO_A = 0.80          # fração dos produtos que o fornecedor A vende
FRACAO_B = 0.80          # idem para o B (a interseção serve de gabarito)
FRACAO_B_SEM_GTIN = 0.12  # itens do B sem GTIN: obrigam a reconciliar por nome/marca/quantidade


# ----------------------------------------------------------------------------
# 1. Obter dados do OFF
# ----------------------------------------------------------------------------
ERROS_TEMPORARIOS = {429, 500, 502, 503, 504}


def descarregar(categoria: str, n: int, pais: str = "portugal", tentativas: int = 5) -> list[dict]:
    """Pede produtos à API v2 do OFF. A pesquisa do OFF falha por vezes com 503 (servidor
    sobrecarregado), por isso repete com espera crescente antes de desistir."""
    params = {
        "categories_tags_en": categoria,
        "fields": "code,product_name,brands,quantity",
        "page_size": n,
    }
    if pais and pais.lower() != "todos":
        params["countries_tags_en"] = pais
    url = "https://world.openfoodfacts.org/api/v2/search?" + urllib.parse.urlencode(params)
    # O OFF pede um User-Agent identificável
    req = urllib.request.Request(url, headers={"User-Agent": "WSW3-projeto-estudante/1.0"})
    for i in range(1, tentativas + 1):
        try:
            with urllib.request.urlopen(req, timeout=60) as resp:
                return json.load(resp).get("products", [])
        except urllib.error.HTTPError as e:
            temporario, motivo = e.code in ERROS_TEMPORARIOS, f"HTTP {e.code}"
        except (urllib.error.URLError, TimeoutError) as e:
            temporario, motivo = True, str(e)
        if not temporario or i == tentativas:
            sys.exit(f"Falhou ({motivo}) ao pedir {url}\n"
                     "Se for 503, o servidor do OFF está sobrecarregado: tenta daqui a uns minutos, "
                     "com --n mais pequeno (ex.: 100), ou usa --usar-cache se já tens off_raw.json.")
        espera = 5 * 2 ** (i - 1)  # 5, 10, 20, 40 s
        print(f"Tentativa {i}/{tentativas} falhou ({motivo}); nova tentativa em {espera}s...")
        time.sleep(espera)


# ----------------------------------------------------------------------------
# 2. Limpeza e normalização da quantidade
# ----------------------------------------------------------------------------
_QTD = re.compile(r"^\s*(\d+(?:[.,]\d+)?)\s*(kg|g|l|cl|ml)\s*$", re.IGNORECASE)
# fator para a unidade base (g ou ml) e nome da unidade base
_BASE = {"kg": (1000, "G"), "g": (1, "G"), "l": (1000, "ML"), "cl": (10, "ML"), "ml": (1, "ML")}


def parse_quantidade(texto: str):
    """'1 L' -> (1000.0, 'ML'); '500g' -> (500.0, 'G'); devolve None se não for simples."""
    m = _QTD.match(texto or "")
    if not m:
        return None
    valor = float(m.group(1).replace(",", "."))
    fator, base = _BASE[m.group(2).lower()]
    return valor * fator, base


def limpar(produtos: list[dict]) -> list[dict]:
    vistos, limpos = set(), []
    for p in produtos:
        ean = (p.get("code") or "").strip()
        nome = (p.get("product_name") or "").strip()
        marca = (p.get("brands") or "").split(",")[0].strip()
        qtd_txt = (p.get("quantity") or "").strip()
        qtd = parse_quantidade(qtd_txt)
        if not (ean.isdigit() and len(ean) in (8, 12, 13)):
            continue
        if not (nome and marca and qtd) or ean in vistos:
            continue
        vistos.add(ean)
        limpos.append({"ean": ean, "nome": nome, "marca": marca,
                       "qtd_txt": qtd_txt, "qtd_valor": qtd[0], "qtd_base": qtd[1]})
    return limpos


# ----------------------------------------------------------------------------
# 3. Fornecedor A (CSV) e Fornecedor B (XML)
# ----------------------------------------------------------------------------
def fmt_pt(x: float) -> str:
    return f"{x:.2f}".replace(".", ",")


def escrever_a(itens, rng, cat_a, iva, caminho):
    """Cada item recebe preço (com IVA), stock e uma referência interna."""
    linhas = []
    for i, p in enumerate(itens, start=1):
        preco_com_iva = round(rng.uniform(0.5, 4.0), 2)
        linhas.append({
            "ref_interna": f"A-{i:05d}",
            "ean": p["ean"],
            "designacao": f"{p['nome']} {p['marca']} {p['qtd_txt']}",  # tudo misturado no texto
            "marca": p["marca"],
            "categoria": cat_a,
            "quantidade": p["qtd_txt"],
            "preco_unit": fmt_pt(preco_com_iva),
            "iva_pct": iva,
            "stock": rng.randint(0, 400),
        })
        p["ref_a"] = linhas[-1]["ref_interna"]
        p["preco_a"] = preco_com_iva
    # ISO-8859-1 como muitos ficheiros reais; carateres fora do latin-1 passam a '?'
    with open(caminho, "w", encoding="iso-8859-1", errors="replace", newline="") as f:
        w = csv.DictWriter(f, fieldnames=list(linhas[0].keys()), delimiter=";")
        w.writeheader()
        w.writerows(linhas)


def escrever_b(itens, rng, cod_b, iva, caminho):
    """Preço SEM IVA (com margem própria), unidades separadas, alguns itens sem GTIN."""
    raiz = ET.Element("catalogue", supplier="B", currency="EUR")
    for i, p in enumerate(itens, start=1):
        id_b = f"B-{7000 + i}"
        item = ET.SubElement(raiz, "item", id=id_b,
                             available="true" if rng.random() > 0.1 else "false")
        if rng.random() > FRACAO_B_SEM_GTIN:
            ET.SubElement(item, "gtin").text = p["ean"]
            p["gtin_em_b"] = "sim"
        else:
            p["gtin_em_b"] = "nao"
        ET.SubElement(item, "title", lang="und").text = p["nome"]
        ET.SubElement(item, "brand").text = p["marca"]
        ET.SubElement(item, "category", code=cod_b)
        valor = int(p["qtd_valor"]) if p["qtd_valor"] == int(p["qtd_valor"]) else p["qtd_valor"]
        ET.SubElement(item, "size", value=str(valor), unit=p["qtd_base"])
        sem_iva = round(rng.uniform(0.5, 4.0) / (1 + iva / 100), 2)
        ET.SubElement(item, "price", vat_included="false").text = f"{sem_iva:.2f}"
        ET.SubElement(item, "country_of_origin").text = "PT"
        p["id_b"] = id_b
    ET.indent(raiz)
    ET.ElementTree(raiz).write(caminho, encoding="utf-8", xml_declaration=True)


def escrever_gabarito(itens, caminho):
    """Só os produtos presentes nos dois fornecedores."""
    with open(caminho, "w", encoding="utf-8", newline="") as f:
        w = csv.writer(f)
        w.writerow(["ean", "ref_interna_a", "id_b", "gtin_presente_em_b"])
        for p in itens:
            if "ref_a" in p and "id_b" in p:
                w.writerow([p["ean"], p["ref_a"], p["id_b"], p["gtin_em_b"]])


# ----------------------------------------------------------------------------
def gerar(produtos_limpos, categoria, pasta=AQUI):
    cat_a, cod_b, iva = CATEGORIAS[categoria]
    rng = random.Random(SEED)
    itens = [dict(p) for p in produtos_limpos]
    rng.shuffle(itens)

    em_a = [p for p in itens if rng.random() < FRACAO_A]
    em_b = [p for p in itens if rng.random() < FRACAO_B]
    # os dicionários são partilhados, por isso o gabarito apanha os que estão nos dois
    escrever_a(em_a, rng, cat_a, iva, pasta / "fornecedor_a.csv")
    escrever_b(em_b, rng, cod_b, iva, pasta / "fornecedor_b.xml")
    escrever_gabarito(itens, pasta / "gabarito.csv")
    comuns = sum(1 for p in itens if "ref_a" in p and "id_b" in p)
    print(f"A: {len(em_a)} itens | B: {len(em_b)} itens | produtos em ambos: {comuns}")


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--categoria", default="milks", choices=sorted(CATEGORIAS))
    ap.add_argument("--n", type=int, default=200, help="produtos a pedir ao OFF")
    ap.add_argument("--pais", default="portugal",
                    help="filtra por país de venda; 'todos' = sem filtro (pedido mais leve)")
    ap.add_argument("--usar-cache", action="store_true", help="usar off_raw.json em vez de chamar a API")
    args = ap.parse_args()

    cache = AQUI / "off_raw.json"
    if args.usar_cache and cache.exists():
        brutos = json.loads(cache.read_text(encoding="utf-8"))
    else:
        brutos = descarregar(args.categoria, args.n, args.pais)
        cache.write_text(json.dumps(brutos, ensure_ascii=False, indent=1), encoding="utf-8")
    limpos = limpar(brutos)
    print(f"OFF: {len(brutos)} recebidos, {len(limpos)} utilizáveis (EAN, nome, marca e quantidade simples)")
    if len(limpos) < 30:
        raise SystemExit("Poucos produtos utilizáveis: aumenta --n ou muda de categoria.")
    gerar(limpos, args.categoria)


if __name__ == "__main__":
    main()
