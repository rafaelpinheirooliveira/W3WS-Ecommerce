#!/usr/bin/env python3
"""Compara a reconciliação do serviço semantic com o gabarito.csv.

O gabarito só existe no PC (nunca é montado em contentores): serve para medir a qualidade da
reconciliação, não para a produzir. Corre com a stack em cima:

    $env:ADMIN_PASSWORD = "..."     # a do .env
    python dados/avaliar_reconciliacao.py

Pede ao semantic (como administrador) a ligação de cada oferta ao seu produto e verifica,
para cada par do gabarito, se as duas ofertas ficaram no mesmo produto.
"""
import csv
import json
import os
import sys
import urllib.request

BASE = os.environ.get("API", "http://localhost:8080")
GABARITO = os.environ.get("GABARITO", os.path.join(os.path.dirname(__file__), "gabarito.csv"))

QUERY = """PREFIX : <https://example.org/marketplace#>
SELECT ?ref ?produto ?metodo WHERE {
  ?o :supplierRef ?ref ; :forProduct ?produto ; :matchMethod ?metodo .
}"""


def call(path, body, token=None):
    req = urllib.request.Request(BASE + path, data=json.dumps(body).encode(), method="POST",
                                 headers={"Content-Type": "application/json"})
    if token:
        req.add_header("Authorization", "Bearer " + token)
    with urllib.request.urlopen(req, timeout=30) as resp:
        return json.load(resp)


def evaluate(rows, gabarito):
    """rows: [{ref, produto, metodo}]; gabarito: [{ean, ref_interna_a, id_b, gtin_presente_em_b}]."""
    product = {r["ref"]: r["produto"] for r in rows}
    method = {r["ref"]: r["metodo"] for r in rows}
    expected = {(g["ref_interna_a"], g["id_b"]) for g in gabarito}

    ok, missed, no_gtin_ok, no_gtin_total = [], [], 0, 0
    for g in gabarito:
        a, b = g["ref_interna_a"], g["id_b"]
        sem_gtin = g["gtin_presente_em_b"].strip().lower() == "nao"
        no_gtin_total += sem_gtin
        if a in product and b in product and product[a] == product[b]:
            ok.append((a, b))
            no_gtin_ok += sem_gtin
        else:
            missed.append((a, b, method.get(b, "?")))

    # falsas junções: produtos com uma oferta A e uma B que o gabarito não considera o mesmo
    by_product = {}
    for ref, prod in product.items():
        by_product.setdefault(prod, []).append(ref)
    false_merges = []
    for refs in by_product.values():
        a_refs = [r for r in refs if r.startswith("A-")]
        b_refs = [r for r in refs if r.startswith("B-")]
        for a in a_refs:
            for b in b_refs:
                if (a, b) not in expected:
                    false_merges.append((a, b))
    return {"pares": len(gabarito), "corretos": len(ok), "falhados": missed,
            "sem_gtin_total": no_gtin_total, "sem_gtin_corretos": no_gtin_ok, "falsas_juncoes": false_merges}


def main():
    password = os.environ.get("ADMIN_PASSWORD")
    if not password:
        sys.exit("Define ADMIN_PASSWORD (a palavra-passe do administrador no .env).")
    token = call("/api/v1/auth/login", {"email": os.environ.get("ADMIN_EMAIL", "admin@demo.pt"),
                                        "password": password})["access_token"]
    rows = call("/api/v1/semantic/sparql", {"query": QUERY}, token)["rows"]
    with open(GABARITO, newline="", encoding="utf-8") as f:
        gabarito = list(csv.DictReader(f))

    r = evaluate(rows, gabarito)
    print(f"Pares no gabarito:            {r['pares']}")
    print(f"Reconciliados corretamente:   {r['corretos']}")
    print(f"  dos quais sem GTIN no B:    {r['sem_gtin_corretos']} de {r['sem_gtin_total']}")
    print(f"Falsas junções (erros graves): {len(r['falsas_juncoes'])}")
    for a, b in r["falsas_juncoes"]:
        print(f"   {a} + {b} juntos, mas o gabarito não os liga")
    print(f"Pares não reconciliados:      {len(r['falhados'])}")
    for a, b, m in r["falhados"]:
        print(f"   {a} / {b} (método da oferta B: {m})")


if __name__ == "__main__":
    main()
