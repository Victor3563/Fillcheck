# Время получения отчёта

Прокси-метрика PRD: время от запуска теста до готового отчёта. Целевое значение командой не задано (ROADMAP, Q6). Каждая запись фиксирует историю, алгоритм, настройки и железо, как требует RTM.

## 2026-10-17 · синтетический полный день

| Что | Значение |
| --- | --- |
| Данные | `fillcheck synth -minutes 390` (seed 1): SYNTH, 09:30–16:00, 541 208 событий, 10 уровней; message 21 МБ, orderbook 148 МБ |
| Стратегия | `maker`, size 100, max_position 500 |
| Модели | все пять, `slippage_ticks: 1` |
| Версия движка | коммит `41da3f2` |
| Железо | 4 vCPU Intel Xeon 2.1 ГГц, Linux, Go 1.24.7 |
| `fillcheck run` | 3,9 с от запуска до сохранённого отчёта, включая чтение и хеширование файлов; пик памяти 693 МБ |
| `fillcheck replay`, `GOMAXPROCS=1` | 5,1 с, результаты совпали побайтно |

Пять моделей идут параллельно, поэтому на одном ядре повтор медленнее. Память занимают в основном снимки стакана для сверки (ROADMAP, D2).

Как повторить:

```bash
make build
bin/fillcheck synth -out data -minutes 390
cat > day.yaml <<'YAML'
instrument: SYNTH
data:
  message: data/SYNTH_2012-06-21_34200000_57600000_message_10.csv
  orderbook: data/SYNTH_2012-06-21_34200000_57600000_orderbook_10.csv
strategy:
  name: maker
  params: {size: 100, max_position: 500}
YAML
time bin/fillcheck run day.yaml
```
