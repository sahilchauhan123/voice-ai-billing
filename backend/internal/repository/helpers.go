package repository

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"bolobhai/internal/domain"
)

const DefaultShopID = "11111111-1111-1111-1111-111111111111"

func DefaultSettings(shop domain.Shop) domain.Settings {
	return domain.Settings{
		Company: domain.CompanySettings{
			Name:      shop.Name,
			GSTIN:     shop.GSTIN,
			StateCode: shop.StateCode,
			Address:   shop.Address,
			Phone:     shop.Phone,
		},
		Document: domain.DocumentSettings{
			FinancialYearStartMonth: 4,
			DefaultNotes:            "Thank you for your business!",
			PricesIncludeTax:        false,
			AutoRoundOff:            true,
		},
		Inventory: domain.InventorySettings{
			NegativeStockAllowed: true,
			LowStockAlerts:       true,
		},
		Voice: domain.VoiceSettings{
			Language:          "hinglish",
			VoiceID:           "ishita_enhi_companion",
			SpeechSpeed:       1.0,
			AutoStopSilenceMs: 1200,
			MaxRecordingMs:    15000,
		},
		Reminders: domain.ReminderSettings{
			MessageTone: "default",
		},
	}
}

func FormatQty(milli int64) string {
	return fmt.Sprintf("%.3f", float64(milli)/1000.0)
}

func ParseDecimalMilliSigned(s string) (int64, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(f * 1000.0)), nil
}

func FormatInvoiceNumber(now time.Time, seq int) string {
	y := now.Year()
	if now.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%d-%02d/%04d", y, (y+1)%100, seq)
}

func PeriodRange(period, fromStr, toStr string) (string, string) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	if loc == nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	today := now.Format("2006-01-02")

	switch period {
	case "yesterday":
		y := now.AddDate(0, 0, -1).Format("2006-01-02")
		return y, y
	case "this_week":
		offset := (int(now.Weekday()) + 6) % 7
		start := now.AddDate(0, 0, -offset).Format("2006-01-02")
		return start, today
	case "this_month":
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).Format("2006-01-02")
		return start, today
	case "last_month":
		firstThis := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		firstLast := firstThis.AddDate(0, -1, 0)
		lastDay := firstThis.AddDate(0, 0, -1)
		return firstLast.Format("2006-01-02"), lastDay.Format("2006-01-02")
	case "custom":
		if fromStr != "" && toStr != "" {
			return fromStr, toStr
		}
		return "1970-01-01", "2999-12-31"
	default: // today
		return today, today
	}
}

func SeedParties(shopID string) []domain.Party {
	return []domain.Party{
		{ID: "22222222-2222-2222-2222-222222222201", ShopID: shopID, Name: "Sharma ji", Phone: "919876543210", StateCode: "03", BalancePaise: 150000},
		{ID: "22222222-2222-2222-2222-222222222202", ShopID: shopID, Name: "Gupta Traders", Phone: "919876543211", StateCode: "03", BalancePaise: 420000},
		{ID: "22222222-2222-2222-2222-222222222203", ShopID: shopID, Name: "Aggarwal Medical", Phone: "919876543212", StateCode: "03", BalancePaise: 85000},
		{ID: "22222222-2222-2222-2222-222222222204", ShopID: shopID, Name: "Verma Electricals", Phone: "919876543213", StateCode: "07", BalancePaise: 0},
	}
}

func SeedItems(shopID string) []domain.Item {
	return []domain.Item{
		{
			ID: "33333333-3333-3333-3333-333333333301", ShopID: shopID, Name: "Cement", Unit: "bag",
			DefaultRatePaise: 45000, GSTRateBps: 1800, HSNSAC: "2523", StockQty: "48.000", LowStockThreshold: "10.000",
			Aliases: []domain.ItemAlias{
				{ID: "44444444-4444-4444-4444-444444444401", Alias: "bori cement"},
				{ID: "44444444-4444-4444-4444-444444444402", Alias: "ultratech"},
				{ID: "44444444-4444-4444-4444-444444444403", Alias: "ambuja"},
			},
		},
		{
			ID: "33333333-3333-3333-3333-333333333302", ShopID: shopID, Name: "Sariya 12mm", Unit: "kg",
			DefaultRatePaise: 6800, GSTRateBps: 1800, HSNSAC: "7214", StockQty: "250.000", LowStockThreshold: "50.000",
			Aliases: []domain.ItemAlias{
				{ID: "44444444-4444-4444-4444-444444444404", Alias: "sariya"},
				{ID: "44444444-4444-4444-4444-444444444405", Alias: "tmt bar"},
			},
		},
		{
			ID: "33333333-3333-3333-3333-333333333303", ShopID: shopID, Name: "Asian Paint 4L", Unit: "pcs",
			DefaultRatePaise: 125000, GSTRateBps: 1800, HSNSAC: "3209", StockQty: "4.000", LowStockThreshold: "5.000",
			Aliases: []domain.ItemAlias{
				{ID: "44444444-4444-4444-4444-444444444406", Alias: "paint"},
				{ID: "44444444-4444-4444-4444-444444444407", Alias: "rang"},
			},
		},
		{
			ID: "33333333-3333-3333-3333-333333333304", ShopID: shopID, Name: "PVC Pipe 1 inch", Unit: "pcs",
			DefaultRatePaise: 18000, GSTRateBps: 1800, HSNSAC: "3917", StockQty: "35.000", LowStockThreshold: "10.000",
			Aliases: []domain.ItemAlias{
				{ID: "44444444-4444-4444-4444-444444444408", Alias: "pipe"},
				{ID: "44444444-4444-4444-4444-444444444409", Alias: "pvc"},
			},
		},
		{
			ID: "33333333-3333-3333-3333-333333333305", ShopID: shopID, Name: "Chawal", Unit: "kg",
			DefaultRatePaise: 6000, GSTRateBps: 500, HSNSAC: "1006", StockQty: "100.000", LowStockThreshold: "20.000",
			Aliases: []domain.ItemAlias{
				{ID: "44444444-4444-4444-4444-444444444410", Alias: "rice"},
				{ID: "44444444-4444-4444-4444-444444444411", Alias: "basmati chawal"},
			},
		},
		{
			ID: "33333333-3333-3333-3333-333333333306", ShopID: shopID, Name: "Chini", Unit: "kg",
			DefaultRatePaise: 4500, GSTRateBps: 500, HSNSAC: "1701", StockQty: "80.000", LowStockThreshold: "15.000",
			Aliases: []domain.ItemAlias{
				{ID: "44444444-4444-4444-4444-444444444412", Alias: "cheeni"},
				{ID: "44444444-4444-4444-4444-444444444413", Alias: "sugar"},
			},
		},
	}
}

