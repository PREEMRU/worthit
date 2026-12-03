package compare

import "testing"

func TestMinimumAndMaximum(t *testing.T) {
	grams := int64(1800)
	offer := Offer{Laptop: &LaptopSpecs{WeightG: &grams}}
	weight := Metric{Key: "weight", Unit: "г"}
	if weight.Evaluate(1800, offer).Status != "Подходит" ||
		weight.Evaluate(1700, offer).Status != "Не подходит" ||
		weight.Evaluate(1800, Offer{}).Status != "Уточнить" {
		t.Fatal("maximum weight should accept the boundary and distinguish unknown values")
	}
}

func TestBargainEstimateBounds(t *testing.T) {
	offer := Offer{Condition: "used", Price: 100000}
	baseline := EstimateBargain(offer, 80000, 0)
	if baseline.Chance != "≈ 55%" || baseline.Extrapolated || baseline.Total != "Уточнить доплаты" {
		t.Fatalf("unexpected baseline: %+v", baseline)
	}
	extrapolated := EstimateBargain(offer, 90000, 0)
	if extrapolated.Chance != "≈ 70%" || !extrapolated.Extrapolated {
		t.Fatalf("unexpected extrapolation: %+v", extrapolated)
	}
	for _, proposed := range []int64{10000, 100000, 110000} {
		if got := EstimateBargain(offer, proposed, 0); got.Chance != "" {
			t.Errorf("unexpected probability at %d: %+v", proposed, got)
		}
	}
	offer.Condition = "new"
	if result := EstimateBargain(offer, 90000, 0); result != (BargainEstimate{}) {
		t.Fatalf("new offer produced an estimate: %+v", result)
	}
}
