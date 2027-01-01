# Novas limpezas (0.3.0): plano

**Spec:** `docs/superpowers/specs/2027-01-01-novas-limpezas-design.md`

**Restrições:** nenhuma dependência nova; os três sistemas compilam; testes com HOME temporário e comandos
falsos; nada é limpo de verdade na máquina; textos novos em português e inglês.

- [ ] **1. Base.** `Kind`, `Paths` e `trash_paths` no modelo; `StillOffered` no scanner; conferência no cleaner.
- [ ] **2. Android SDK.** `android_sdk.go` e testes: imagem em uso, imagem livre, AVD ilegível, AVD fora do lugar padrão.
- [ ] **3. CLIs de agentes.** `agent_clis.go` e testes: atual, mais nova, em uso, sem `current`, script `.bak`.
- [ ] **4. Colima.** `colima.go` (perfis, discos, trim) e testes: ligado, `in_use_by`, trim com falha, ganho real.
- [ ] **5. electron-builder.** `electron_builder.go` e testes: versão única, fora do git, manifesto, `dist` seguro.
- [ ] **6. Caches Chromium.** Descoberta, app aberto, pasta `Cache` que não é do Chromium.
- [ ] **7. GoogleUpdater, Orca e pastas de agentes.** Andarilho comum com orçamento próprio; atividade do worktree.
- [ ] **8. Totais sem repetição** na varredura e na limpeza.
- [ ] **9. App, README e versão 0.3.0**, com uma fonte só para a versão.
- [ ] **10. Verificação:** `make test`, `make macos`, `make cli-all`, varredura por categoria e tela.
