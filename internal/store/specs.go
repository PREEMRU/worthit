package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"worthbuying/internal/compare"
)

func loadOffers(ctx context.Context, tx *sql.Tx, comparisonID int64, category compare.Category, pairIDs ...int64) ([]compare.Offer, error) {
	const common = `SELECT offers.id, title, price_kop, condition, version,
		coalesce(source_url, ''), extra_cost_kop, coalesce(extra_note, ''), negotiation_status, finalist, inspection_note, `
	args := []any{comparisonID}
	list := ` WHERE comparison_id = ?`
	if len(pairIDs) == 2 {
		list += ` AND offers.id IN (?, ?)`
		args = append(args, pairIDs[0], pairIDs[1])
	}
	list += ` ORDER BY offers.id`
	query := common + `coalesce(cpu, ''), coalesce(gpu, ''), ram_gb, storage_gb, screen_hundredths, refresh_hz, weight_g
		FROM offers LEFT JOIN laptop_specs ON offer_id = offers.id` + list
	if category == compare.Phone {
		query = common + `storage_gb, ram_gb, battery_health_pct, screen_hundredths, coalesce(os, ''), battery_mah, refresh_hz, esim
			FROM offers LEFT JOIN phone_specs ON offer_id = offers.id` + list
	}
	if category == compare.PC {
		query = common + `coalesce(own_build, 0), coalesce(cpu, ''), coalesce(gpu, ''), ram_gb, storage_gb,
			coalesce(ram_model, ''), coalesce(storage_model, ''), coalesce(motherboard, ''), coalesce(psu, ''), coalesce(pc_case, ''), coalesce(cooler, ''), coalesce(part_prices, ''),
			coalesce(cpu_socket, ''), coalesce(board_socket, ''), coalesce(ram_type, ''), coalesce(board_ram_type, '')
			FROM offers LEFT JOIN pc_specs ON offer_id = offers.id` + list
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var offers []compare.Offer
	for rows.Next() {
		var offer compare.Offer
		var laptop compare.LaptopSpecs
		var phone compare.PhoneSpecs
		var pc compare.PCSpecs
		var prices string
		fields := []any{&offer.ID, &offer.Title, &offer.Price, &offer.Condition, &offer.Version,
			&offer.SourceURL, &offer.ExtraCost, &offer.ExtraNote, &offer.NegotiationStatus, &offer.Finalist, &offer.InspectionNote}
		switch category {
		case compare.PC:
			fields = append(fields, &pc.Build, &pc.CPU, &pc.GPU, &pc.RAMGB, &pc.StorageGB, &pc.RAMModel, &pc.StorageModel, &pc.Motherboard, &pc.PSU, &pc.Case, &pc.Cooler, &prices,
				&pc.CPUSocket, &pc.BoardSocket, &pc.RAMType, &pc.BoardRAMType)
		case compare.Phone:
			fields = append(fields, &phone.StorageGB, &phone.RAMGB, &phone.BatteryHealthPct, &phone.ScreenHundredths,
				&phone.OS, &phone.BatteryMAh, &phone.RefreshHz, &phone.ESIM)
		default:
			fields = append(fields, &laptop.CPU, &laptop.GPU, &laptop.RAMGB, &laptop.StorageGB,
				&laptop.ScreenHundredths, &laptop.RefreshHz, &laptop.WeightG)
		}
		if err := rows.Scan(fields...); err != nil {
			return nil, err
		}
		if laptop != (compare.LaptopSpecs{}) {
			offer.Laptop = &laptop
		}
		if phone != (compare.PhoneSpecs{}) {
			offer.Phone = &phone
		}
		if prices != "" {
			if err := json.Unmarshal([]byte(prices), &pc.Prices); err != nil {
				return nil, err
			}
			offer.PC = &pc
		}
		offers = append(offers, offer)
	}
	return offers, rows.Err()
}

// Only call saveSpecs after the offer ID has been scoped to the owner and category.
// A nil block comes from legacy forms and leaves existing specifications untouched.
func saveSpecs(ctx context.Context, tx *sql.Tx, category compare.Category, id int64, offer compare.Offer) (bool, error) {
	var result sql.Result
	var err error
	var compatibilityChanges int64
	switch category {
	case compare.Laptop:
		specs := offer.Laptop
		if specs == nil {
			return false, nil
		}
		if *specs == (compare.LaptopSpecs{}) {
			result, err = tx.ExecContext(ctx, `DELETE FROM laptop_specs WHERE offer_id = ?`, id)
			break
		}
		result, err = tx.ExecContext(ctx, `
			INSERT INTO laptop_specs(offer_id, cpu, gpu, ram_gb, storage_gb, screen_hundredths, refresh_hz, weight_g)
			VALUES (?, nullif(?, ''), nullif(?, ''), ?, ?, ?, ?, ?)
			ON CONFLICT(offer_id) DO UPDATE SET cpu = excluded.cpu, gpu = excluded.gpu, ram_gb = excluded.ram_gb,
				storage_gb = excluded.storage_gb, screen_hundredths = excluded.screen_hundredths,
				refresh_hz = excluded.refresh_hz, weight_g = excluded.weight_g
			WHERE (cpu, gpu, ram_gb, storage_gb, screen_hundredths, refresh_hz, weight_g) IS NOT
				(excluded.cpu, excluded.gpu, excluded.ram_gb, excluded.storage_gb, excluded.screen_hundredths,
				 excluded.refresh_hz, excluded.weight_g)`, id, specs.CPU, specs.GPU, specs.RAMGB, specs.StorageGB,
			specs.ScreenHundredths, specs.RefreshHz, specs.WeightG)
	case compare.Phone:
		specs := offer.Phone
		if specs == nil {
			return false, nil
		}
		if *specs == (compare.PhoneSpecs{}) {
			result, err = tx.ExecContext(ctx, `DELETE FROM phone_specs WHERE offer_id = ?`, id)
			break
		}
		result, err = tx.ExecContext(ctx, `
			INSERT INTO phone_specs(offer_id, storage_gb, ram_gb, battery_health_pct, screen_hundredths, os, battery_mah, refresh_hz, esim)
			VALUES (?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?)
			ON CONFLICT(offer_id) DO UPDATE SET storage_gb = excluded.storage_gb, ram_gb = excluded.ram_gb,
				battery_health_pct = excluded.battery_health_pct, screen_hundredths = excluded.screen_hundredths,
				os = excluded.os, battery_mah = excluded.battery_mah, refresh_hz = excluded.refresh_hz, esim = excluded.esim
			WHERE (storage_gb, ram_gb, battery_health_pct, screen_hundredths, os, battery_mah, refresh_hz, esim) IS NOT
				(excluded.storage_gb, excluded.ram_gb, excluded.battery_health_pct, excluded.screen_hundredths,
				 excluded.os, excluded.battery_mah, excluded.refresh_hz, excluded.esim)`, id, specs.StorageGB, specs.RAMGB,
			specs.BatteryHealthPct, specs.ScreenHundredths, specs.OS, specs.BatteryMAh, specs.RefreshHz, specs.ESIM)
	case compare.PC:
		specs := offer.PC
		if specs == nil {
			return false, nil
		}
		prices, marshalErr := json.Marshal(specs.Prices)
		if marshalErr != nil {
			return false, marshalErr
		}
		result, err = tx.ExecContext(ctx, `
			INSERT INTO pc_specs(offer_id, own_build, cpu, gpu, ram_gb, storage_gb, ram_model, storage_model, motherboard, psu, pc_case, cooler, part_prices)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(offer_id) DO UPDATE SET cpu=excluded.cpu, gpu=excluded.gpu, ram_gb=excluded.ram_gb,
				storage_gb=excluded.storage_gb, ram_model=excluded.ram_model, storage_model=excluded.storage_model, motherboard=excluded.motherboard, psu=excluded.psu,
				pc_case=excluded.pc_case, cooler=excluded.cooler, part_prices=excluded.part_prices
			WHERE (cpu, gpu, ram_gb, storage_gb, ram_model, storage_model, motherboard, psu, pc_case, cooler, part_prices) IS NOT
				(excluded.cpu, excluded.gpu, excluded.ram_gb, excluded.storage_gb, excluded.ram_model, excluded.storage_model, excluded.motherboard, excluded.psu,
				excluded.pc_case, excluded.cooler, excluded.part_prices)`, id, specs.Build, specs.CPU, specs.GPU,
			specs.RAMGB, specs.StorageGB, specs.RAMModel, specs.StorageModel, specs.Motherboard, specs.PSU, specs.Case, specs.Cooler, string(prices))
		if err == nil && specs.Build && specs.CompatibilityPresent {
			compatibility, updateErr := tx.ExecContext(ctx, `
				UPDATE pc_specs SET cpu_socket=NULLIF(?, ''), board_socket=NULLIF(?, ''),
					ram_type=NULLIF(?, ''), board_ram_type=NULLIF(?, '')
				WHERE offer_id = ? AND (coalesce(cpu_socket,''), coalesce(board_socket,''), coalesce(ram_type,''), coalesce(board_ram_type,'')) IS NOT (?, ?, ?, ?)`,
				specs.CPUSocket, specs.BoardSocket, specs.RAMType, specs.BoardRAMType, id,
				specs.CPUSocket, specs.BoardSocket, specs.RAMType, specs.BoardRAMType)
			if updateErr != nil {
				return false, updateErr
			}
			compatibilityChanges, err = compatibility.RowsAffected()
		}

	default:
		return false, nil
	}
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count != 0 || compatibilityChanges != 0, err
}
