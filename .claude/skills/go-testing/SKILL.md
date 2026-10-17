---
name: go-testing
description: How to write tests in Fillcheck — AAA structure, table-driven tests, fakes vs mocks, golden files, determinism and no-lookahead tests, fuzzing the LOBSTER parser, contract tests for execution models, coverage targets. Load before writing or changing any _test.go file.
---

# Тесты в Fillcheck

Стек: `testing` из stdlib + `github.com/google/go-cmp/cmp` для diff. Без testify, без генераторов моков (ADR-0009).

## Структура AAA — обязательна

Каждый тест (и каждый кейс табличного теста в теле цикла) разбит на три секции с комментариями. Это единственное место в проекте, где комментарии внутри функций обязательны.

```go
func TestTradeQueue_PassiveBuyFillsAfterQueueAhead(t *testing.T) {
	// Arrange
	book := booktest.WithBidLevel(t, 1_000_000, 300)
	model := tradequeue.New()
	mustSubmit(t, model, limitBuy(1_000_000, 100))

	// Act
	fills := model.OnEvent(trade(1_000_000, 350), book)

	// Assert
	want := []market.Fill{{Price: 1_000_000, Qty: 50}}
	if diff := cmp.Diff(want, fills); diff != "" {
		t.Errorf("fills mismatch (-want +got):\n%s", diff)
	}
}
```

Правила:
- Один `// Act` на тест. Два действия — два теста.
- `// Assert` проверяет наблюдаемое поведение через публичный API, а не внутренние поля.
- Если Arrange длиннее 10 строк — вынеси билдер в `xxxtest`-пакет.

## Имена

`Test<Unit>_<Scenario>` или `Test<Unit>_<Condition>_<Expected>`: `TestParseMessage_NegativeSize_ReturnsError`. Подтесты табличных тестов — короткая фраза: `"cancel before activation"`.

Тест на требование ссылается на него в имени: `TestEngine_NoLookahead_NFR04`, `TestRunAll_SameInputsSameResults_NFR02`. Так RTM трассируется `grep`-ом.

## Табличные тесты

Когда у функции несколько входов с одной логикой проверки:

```go
func TestSide_String(t *testing.T) {
	tests := []struct {
		name string
		side market.Side
		want string
	}{
		{name: "buy", side: market.Buy, want: "buy"},
		{name: "sell", side: market.Sell, want: "sell"},
		{name: "unknown", side: market.SideUnknown, want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			side := tt.side

			// Act
			got := side.String()

			// Assert
			if got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}
```

Не делай таблицу, если у кейсов разные Arrange или разные проверки — пиши отдельные тесты. Поле `wantErr error` + `errors.Is` для ошибочных кейсов.

## Сообщения об ошибках

Формат `Func(args) = got, want want`. Используй `t.Errorf`, чтобы увидеть все расхождения; `t.Fatalf` — только если дальше тест бессмыслен (nil вместо объекта). Хелперы вызывают `t.Helper()`.

## Фейки вместо моков

- Зависимость тестируется реальной реализацией, если она быстрая и детерминированная (`book`, `portfolio`).
- Иначе — рукописный фейк в пакете `<pkg>test` (`strategytest.Scripted`, `booktest.Builder`), который можно переиспользовать.
- Мок, проверяющий порядок вызовов, — признак теста реализации. Проверяй результат.

## Обязательные виды тестов в этом проекте

| Что | Где | Как |
| --- | --- | --- |
| Правила каждой модели (ADR-0006) | `internal/exec/<model>` | табличный тест на каждое правило |
| Контракт всех моделей | `internal/exec/exectest` | `exectest.RunContract(t, factory)` вызывается из теста каждой модели: не исполняет больше размера, не исполняет до активации и после отмены, цена не хуже лимита (кроме `slippage`) |
| Парсер LOBSTER | `internal/lobster` | примеры из реальных файлов в `testdata/` + `FuzzParseMessage` |
| Нет будущего (NFR-04, TC-10) | `internal/engine` | две истории, отличающиеся после `t`; записывающая стратегия; вызовы до `t` равны |
| Повтор (NFR-02, TC-08) | `internal/engine` | `RunAll` дважды, результаты `==`; запуск с `-race` |
| Метрики (ADR-0007, TC-04) | `internal/portfolio` | ручной контрольный расчёт в таблице теста |
| Отчёт | `internal/report` | golden-файлы |

## Golden-файлы

Для отчётов и сериализации: `testdata/<name>.golden`, обновление флагом `-update`:

```go
var update = flag.Bool("update", false, "update golden files")
```

После `-update` diff golden-файла просматривается глазами перед коммитом.

## Фаззинг

Парсеры внешних данных получают фазз-тест. Корпус — `testdata/fuzz/`. Свойство: парсер либо возвращает ошибку, либо событие, которое проходит `Validate()`; никогда не паникует.

## Чего не делать

- `time.Sleep` в тестах.
- Зависимость от порядка тестов или общего изменяемого состояния. Используй `t.TempDir()`, `t.Cleanup()`.
- Тест, который проходит при закомментированной реализации.
- Проверка только «нет ошибки» без проверки результата.
- Допуски при сравнении денег: деньги — целые, сравнение `==`.

## Покрытие

Цель — 85% по `internal/exec`, `internal/book`, `internal/portfolio`; 70% в остальных `internal/`. `make cover`. Покрытие — индикатор пропусков, не цель: строчка без проверки результата не считается покрытой.

## TDD для моделей исполнения

Для правил из ADR-0006: сначала тест из ADR, красный; затем минимальная реализация; затем рефакторинг. Новое правило без теста не добавляется.
