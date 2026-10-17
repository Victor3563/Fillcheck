# Fillcheck

Проверяет, сколько прибыли в бэктесте появилось из-за упрощённого исполнения заявок. Одна стратегия прогоняется на данных LOBSTER через пять моделей исполнения — от наивной до восстановленной очереди L3 — и отчёт показывает отклонение каждой модели от эталона.

Статус: этап 1 из 4, см. [docs/ROADMAP.md](docs/ROADMAP.md).

## Требования к окружению

- Go 1.24+
- [golangci-lint](https://golangci-lint.run/welcome/install/) v2.5+
- `make`, `git`, `jq` (для хуков Claude Code)

```bash
make hooks   # подключить git-хуки из .githooks
make check   # всё, что проверяет CI
make build   # bin/fillcheck
```

## Документация

| Файл | Что внутри |
| --- | --- |
| [docs/requirements/](docs/requirements) | PRD, SRS, User Stories, RTM — согласованные требования |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | пакеты, поток данных, инварианты |
| [docs/adr/](docs/adr) | принятые решения с альтернативами |
| [docs/ROADMAP.md](docs/ROADMAP.md) | план, открытые вопросы, технический долг, журнал |
| [CLAUDE.md](CLAUDE.md) | правила для Claude Code; полезно прочитать и людям |

## Правила кода коротко

- Деньги — целые числа, время — только из событий, никакой случайности без seed.
- Комментариев внутри функций нет: понятность достигается именами и маленькими функциями. Исключение — разметка `// Arrange / Act / Assert` в тестах.
- Сообщения коммитов — Conventional Commits: `feat(exec/l3queue): ...`.

Подробно — `.claude/skills/go-style/SKILL.md` и `.claude/skills/go-testing/SKILL.md`.

## Как устроена работа с Claude Code

| Механизм | Файл | Что делает |
| --- | --- | --- |
| Правила проекта | `CLAUDE.md` | порядок работы, жёсткие правила, когда спрашивать |
| Скилы | `.claude/skills/*` | стиль Go, тесты, архитектура, планирование, самопроверка, предметная область |
| Агент-ревьюер | `.claude/agents/reviewer.md` | независимое ревью моделей, метрик и движка |
| SessionStart | `.claude/hooks/session-start.sh` | подгружает текущий этап и открытые вопросы |
| PreToolUse | `pre-edit-guard.sh`, `pre-bash-guard.sh` | запрещает правку требований, принятых ADR, golden-файлов; `--no-verify`, force push, отключение линтеров |
| PostToolUse | `post-edit-go.sh` | форматирует изменённый Go-файл, `go vet`, `commentguard` |
| Stop | `stop-check.sh` | не даёт закончить работу с красным `make check` |
