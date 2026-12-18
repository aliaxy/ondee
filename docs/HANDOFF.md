# Phase Handoff Workflow

Keep one fresh conversation per implementation phase to avoid context drift. Store durable truth in repository docs
and Git commits rather than long prompts.

## Recommended Per-Phase Flow

Use `/grill-me` and `/plan` sequentially across two turns (not combined into one message):

1. **Clarify (`/grill-me`)**: resolve open design choices one at a time without writing code (skip if the phase has no
   ambiguity).
2. **Plan (`/plan`)**: turn locked decisions into a concrete module breakdown and execution plan.
3. **Implement & verify**: execute, run tests/lints, and verify against the budgets in [AGENTS.md](../AGENTS.md).
4. **Handoff**: run the template below before starting a new conversation for the next phase.

### Phase Cadence Reference

| Phase | Suggested Start       | Main Topics to Clarify (If Any)                     |
| :---- | :-------------------- | :-------------------------------------------------- |
| 1     | `/grill-me` → `/plan` | Tray library, `config.yaml` schema, admin UI UX     |
| 2     | `/plan`               | Reuse Phase 1 adapter interfaces; Windows/LHM notes |
| 3     | `/grill-me` → `/plan` | Visual theme, typography, motion, WSS client choice |
| 4     | Direct execution      | LX04 live metrics vs budgets, cleanup & rollback    |

## End-of-Phase Handoff Prompt Template

Paste the following at the end of a completed phase:

```text
本阶段（Phase X）已经验收完成。接下来我会新开一个对话进入 Phase X+1，请帮我做两件事：

1. **同步文档并收尾**：
   - 检查本阶段是否有与 docs/SPEC.md、protocol/PROTOCOL.md、docs/LX04.md 或 AGENTS.md
     不一致的改动或新踩的坑，把必要更新同步进对应文档（不要写废话或流水账）。
   - 确认工作区干净、测试/lint 全绿，并帮我做一次规范的 git commit（如果我还没提交）。

2. **生成下一阶段的开场白（放在代码块里方便我直接复制）**，内容精简但完整，包含：
   - 应该先用 `/grill-me`（如果有未决细节）还是直接 `/plan`；
   - 新对话需要先读哪些文件；
   - 本阶段已完成的内容（附最新 commit hash 与关键产物路径）；
   - 遗留问题 / 已知限制 / 需要下阶段特别避开的坑；
   - 下一阶段（Phase X+1）的明确边界、验收标准与不要越界做的事；
   - 2～3 个建议我在新对话先确认的不确定设计点（如果有）。
```
