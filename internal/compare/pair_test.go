package compare

import "testing"

func TestDealRowsDistinguishUnknownCostsAndBudget(t *testing.T) {
	zero, cost := int64(0), int64(250000)
	rows := DealRows(3000000, Offer{Price: 3000000, ExtraCost: &zero}, Offer{Price: 2900000, ExtraCost: &cost})
	if rows[2].A.Text != "30 000 ₽" || rows[2].B.Text != "31 500 ₽" ||
		rows[3].A.Text != "0 ₽" || rows[3].B.Text != "−1 500 ₽" ||
		rows[4].A.Text != "30 000 ₽" || rows[4].B.Text != "27 500 ₽" {
		t.Fatalf("unexpected deal calculation: %+v", rows)
	}
	rows = DealRows(0, Offer{Price: 2900000}, Offer{Price: 2900000, ExtraCost: &zero})
	if rows[0].A.Note != "Предварительная цена" || rows[0].B.Note != "" ||
		rows[2].A.Text != "Уточнить доплаты" || rows[2].B.Text != "29 000 ₽" ||
		rows[4].A.Text != "Бюджет не задан" || rows[4].B.Text != "Бюджет не задан" {
		t.Fatalf("unexpected unknown deal calculation: %+v", rows)
	}
	rows = DealRows(250000, Offer{Price: 2900000, ExtraCost: &cost}, Offer{Price: 2900000})
	if rows[4].A.Text != "Доплаты исчерпывают бюджет" || rows[4].B.Text != "Уточнить доплаты" {
		t.Fatalf("unexpected seller limit: %+v", rows)
	}
}

func TestSpecificationDifferences(t *testing.T) {
	gb, grams := int64(512), int64(1650)
	a := Offer{Laptop: &LaptopSpecs{CPU: "Core   i3-1115G4", StorageGB: &gb, WeightG: &grams}}
	b := Offer{Laptop: &LaptopSpecs{CPU: "core i3-1115g4", StorageGB: &gb}}
	differences := SpecificationRows(Laptop, a, b, true)
	if len(differences) != 1 || differences[0].Label != "Масса ноутбука" ||
		differences[0].Mark != "Уточнить" || differences[0].A.Text != "1650 г" || differences[0].B.Text != "" {
		t.Fatalf("unexpected laptop differences: %+v", differences)
	}
	supported, unsupported := true, false
	a = Offer{Phone: &PhoneSpecs{ESIM: &supported}}
	b = Offer{Phone: &PhoneSpecs{ESIM: &unsupported}}
	differences = SpecificationRows(Phone, a, b, true)
	if len(differences) != 1 || differences[0].Mark != "Различаются" ||
		differences[0].A.Text != "Да" || differences[0].B.Text != "Нет" {
		t.Fatalf("unexpected phone differences: %+v", differences)
	}
}
