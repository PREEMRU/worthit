package listing

import (
	"maps"
	"testing"
)

func TestCopiedMemoryFormats(t *testing.T) {
	tests := []struct {
		name, text, ram, storage string
	}{
		{"seller abbreviations", "ОЗУ: 8 ГБ\nПЗУ: 256 Гб", "8", "256"},
		{"without separators", "ОЗУ 8 ГБ ПЗУ 256Gb", "8", "256"},
		{"suffixes and slash", "8 GB RAM/256 GB ROM", "8", "256"},
		{"labeled volumes plus", "ОЗУ: 8 ГБ + ПЗУ: 256 ГБ.", "8", "256"},
		{"seller bullets", "• ОЗУ — 16 ГБ  /  ПЗУ — 512 ГБ", "16", "512"},
		{"copied rows", "Объём ОЗУ\r\n\r\n8\u00a0ГБ\r\nОбъём ПЗУ\r\n256\u202fГБ", "8", "256"},
		{"units on labels", "ОЗУ (ГБ): 12; ПЗУ, ГБ: 256", "12", "256"},
		{"copied columns", "ОЗУ\t12 ГБ\tВнутренняя память\t256 GB", "12", "256"},
		{"paired labels", "ОЗУ/ПЗУ: 8/256 ГБ", "8", "256"},
		{"paired labels and separate values", "ОЗУ/ПЗУ\n8/256 ГБ", "8", "256"},
		{"paired reversed", "ROM / RAM — 1 ТБ / 16 GB", "16", "1000"},
		{"paired plus", "RAM + ROM: 12 + 512 GB", "12", "512"},
		{"suffix style", "Продаю, 8GB RAM,256GB ROM, комплект полный.", "8", "256"},
		{"generic label with explicit suffixes", "Память: 16 ГБ ОЗУ / 512 ГБ ПЗУ", "16", "512"},
		{"units and module types", "Оперативная память (ОЗУ): 16 ГБ (DDR4)\nНакопитель: 1,5 ТБ SSD NVMe", "16", "1500"},
		{"technology before capacity", "Оперативная память: LPDDR5X 12GB; Встроенная память: UFS 4.0 256GB", "12", "256"},
		{"grouped digits", "RAM 8 192 МБ; SSD 1 024 ГБ", "8", "1024"},
		{"physical and virtual", "ОЗУ: 8 ГБ (+8 ГБ виртуальной памяти); ПЗУ: 256GB", "8", "256"},
		{"unassigned pair", "Телефон 8/256 ГБ", "", ""},
		{"two variants", "ОЗУ: 8 или 16 ГБ\nSSD: 256 ГБ / 512 ГБ", "", ""},
		{"ambiguous virtual memory", "ОЗУ 8+8 ГБ\nКарта памяти: 512 ГБ", "", ""},
		{"conflicting quotes", "ОЗУ: 8 ГБ; RAM: 16 ГБ; ОЗУ: 8 ГБ; ROM: 512 ГБ", "", "512"},
		{"no arbitrary numbers", "Процессор: Intel Core i5-12450H\nГарантия: 12 месяцев\nНакопитель: Samsung 980 Pro", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			draft := FromText(test.text)
			if draft.Specs["ram_gb"] != test.ram || draft.Specs["storage_gb"] != test.storage {
				t.Fatalf("unexpected specs: %+v, want RAM %q and storage %q", draft.Specs, test.ram, test.storage)
			}
		})
	}
}

func TestCopiedDeviceSpecs(t *testing.T) {
	const input = `Pixel 8
Цена: 28000 руб.
Состояние товара — Б/у
ОС Android 14 | Дисплей: 6,2″ OLED 120 Гц
Аккумулятор 4 575 мА·ч (89%); e-SIM — да
Описание
Комплект полный. Исправен.`
	draft := FromText(input)
	want := map[string]string{
		"os": "android", "screen_hundredths": "6.2", "refresh_hz": "120",
		"battery_mah": "4575", "battery_health_pct": "89", "esim": "1",
	}
	if draft.Title != "Pixel 8" || draft.Price != "28 000" || draft.Condition != "used" ||
		draft.Description != "Комплект полный. Исправен." || !maps.Equal(draft.Specs, want) {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	draft = FromText("Износ батареи: 12%\nНазвание: Asus TUF\nОЗУ -8 ГБ\nЭкран: 1920 × 1080")
	if len(draft.Specs) != 0 {
		t.Fatalf("unexpected specs from wear and refresh rate: %+v", draft.Specs)
	}
}
