# Design: fix-docs-and-license

## Context

Documentação é a porta de entrada da lib (à la carte — usuário avalia um conector
de cada vez). Exemplo que não compila destrói confiança; LICENSE ausente bloqueia
adoção corporativa; release notes imprecisas quebram o contrato de confiança do
versionamento pré-1.0.

## Goals / Non-Goals

**Goals:** README compilável, LICENSE MIT presente, RELEASE_NOTES fiel ao código.
**Non-Goals:** novos docs de governança (Onda 3); mudanças de código.

## Decisions

### D1 — Texto MIT padrão SPDX, copyright "katana-studio contributors", ano 2026
Texto canônico https://opensource.org/license/mit — sem customizações que
prejudiquem reconhecimento automático por ferramentas (GitHub detecta e exibe).

### D2 — Correção factual mínima nas RELEASE_NOTES
A linha incorreta é reescrita para o estado real (nats usa `sync/atomic.Bool`;
clickhouse ainda tem implementação própria, com limpeza planejada). Não reescrevemos
histórico além do factual — release notes de v0.1.0 já "aconteceram".

### D3 — Requirement de spec para impedir regressão
A drift docs↔código só é pega em review se houver regra: a requirement nova torna
"docs refletem a assinatura real" verificável.

## Risks / Trade-offs

- Nenhum relevante — mudanças só em docs.
