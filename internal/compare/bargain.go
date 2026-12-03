package compare

import (
	"fmt"
	"math"
	"strings"
)

type BargainEstimate struct {
	Discount, Chance, Total, BudgetStatus string
	Note                                  string
	Extrapolated                          bool
}

// EstimateBargain approximates the first-offer curve from Backus et al.
// (2020), Figure IX(A). It is a historical cross-category benchmark.
func EstimateBargain(offer Offer, proposed, budget int64) BargainEstimate {
	if offer.Condition != "used" || proposed <= 0 || proposed > offer.Price {
		return BargainEstimate{}
	}
	ratio := float64(proposed) * 100 / float64(offer.Price)
	result := BargainEstimate{
		Discount: strings.Replace(fmt.Sprintf("%.1f%%", 100-ratio), ".", ",", 1),
		Total:    "Уточнить доплаты",
	}
	if offer.ExtraCost != nil {
		total := proposed + *offer.ExtraCost
		result.Total = money(total)
		result.BudgetStatus = BudgetStatus(budget, total)
	}
	switch {
	case proposed == offer.Price:
		result.Note = "Торг не нужен, цена совпадает с объявлением."
	case ratio < 20:
		result.Note = "Недостаточно данных для оценки согласия при такой скидке."
	default:
		// Visually approximated points at 20%, 30%, ..., 80% of listing price.
		// From 80% onward we extend the last segment, rather than invent a new slope.
		points := [...]float64{3, 7, 12, 20, 28, 40, 56}
		segment := min(int((ratio-20)/10), len(points)-2)
		fraction := (ratio - float64(20+10*segment)) / 10
		probability := points[segment] + fraction*(points[segment+1]-points[segment])
		result.Chance = fmt.Sprintf("≈ %.0f%%", 5*math.Round(probability/5))
		result.Extrapolated = ratio > 80
	}
	return result
}
