package report

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Victor3563/Fillcheck/internal/market"
)

// Header describes the test the report belongs to; values are shown as given.
type Header struct {
	RunID         string
	EngineVersion string
	Instrument    string
	Date          string
	Period        string
	Strategy      string
	FeePerShare   string
	Data          []string
}

const (
	notAvailable = "н/д"
	baseCell     = "база"
)

func (r Report) WriteMarkdown(w io.Writer, h Header) error {
	var b strings.Builder
	writeHeader(&b, h)
	r.writeTable(&b)
	writeFooter(&b, r)
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

func writeHeader(b *strings.Builder, h Header) {
	fmt.Fprintf(b, "# Отчёт Fillcheck · тест %s\n\n", h.RunID)
	b.WriteString("| Условие | Значение |\n| --- | --- |\n")
	rows := [][2]string{
		{"Инструмент", h.Instrument},
		{"Дата", h.Date},
		{"Период", h.Period},
		{"Стратегия", h.Strategy},
		{"Комиссия за акцию", "$" + h.FeePerShare},
		{"Версия движка", h.EngineVersion},
	}
	for _, d := range h.Data {
		rows = append(rows, [2]string{"Данные", d})
	}
	for _, row := range rows {
		fmt.Fprintf(b, "| %s | %s |\n", row[0], row[1])
	}
}

func (r Report) writeTable(b *strings.Builder) {
	fmt.Fprintf(b, "\n## Результаты по моделям\n\nБаза сравнения — **%s**. Δ — разница с базой, в скобках — её доля от модуля значения базы.\n\n", r.Baseline)
	b.WriteString("| Модель | PnL, $ | Δ PnL | Сделок | Δ сделок | Макс. просадка, $ | Δ просадки | Позиция | Заявок |\n")
	b.WriteString("| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")
	for _, row := range r.Models {
		m := row.Metrics
		pnl, trades, dd := baseCell, baseCell, baseCell
		if row.Deviation != nil {
			pnl = moneyDelta(row.Deviation.PnL)
			trades = countDelta(row.Deviation.Trades)
			dd = moneyDelta(row.Deviation.MaxDrawdown)
		}
		fmt.Fprintf(b, "| %s | %s | %s | %d | %s | %s | %s | %d | %d |\n",
			modelCell(row), m.PnL.Dollars(), pnl, m.Trades, trades, m.MaxDrawdown.Dollars(), dd, m.Position, row.Orders)
	}
}

func modelCell(row Row) string {
	cell := fmt.Sprintf("%s (`%s`)", row.Title, row.Model)
	if row.IsBaseline {
		return "**" + cell + "**"
	}
	return cell
}

func moneyDelta(d Delta) string {
	return signed(market.Money(d.Abs).Dollars(), d.Abs) + " (" + relative(d.Rel) + ")"
}

func countDelta(d Delta) string {
	return signed(strconv.FormatInt(d.Abs, 10), d.Abs) + " (" + relative(d.Rel) + ")"
}

func signed(text string, v int64) string {
	if v > 0 {
		return "+" + text
	}
	return text
}

func relative(rel *float64) string {
	if rel == nil {
		return notAvailable
	}
	const percent = 100
	return fmt.Sprintf("%+.2f%%", *rel*percent)
}

func writeFooter(b *strings.Builder, r Report) {
	b.WriteString("\nPnL — изменение капитала за период: деньги плюс позиция по середине спреда после последнего события. ")
	b.WriteString("Просадка — наибольшее падение капитала от предыдущего максимума. ")
	fmt.Fprintf(b, "«%s» — значение базы равно нулю.\n", notAvailable)
	if r.DataCorrections > 0 {
		fmt.Fprintf(b, "\nСтакан сверен со снимками orderbook-файла: исправлено уровней — %d. Это заявки, выставленные до начала данных.\n", r.DataCorrections)
	}
	b.WriteString("\nL3 — эталон внутри этого сравнения, а не гарантия результата реальной торговли.\n")
}
