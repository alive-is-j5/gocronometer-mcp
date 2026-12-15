package main

import "testing"

func TestParseDailyTotals(t *testing.T) {
	raw := "Date,Energy (kcal),Sodium (mg),Fat (g),Cholesterol (mg),Saturated (g),Protein (g),Completed\n2026-12-15,180.5,12,20,60,12.5,1.2,false\n"
	got, err := parseDailyTotals("2026-12-15", raw, 4)
	if err != nil {
		t.Fatal(err)
	}
	if got.EnergyKcal != 180.5 || got.SaturatedFatG != 12.5 || got.CholesterolMg != 60 || got.FatG != 20 || got.FoodCount != 4 {
		t.Errorf("got %+v", got)
	}
	empty, err := parseDailyTotals("2026-12-16", "Date,Energy (kcal)\n", 0)
	if err != nil || empty.EnergyKcal != 0 {
		t.Errorf("empty day: %+v, %v", empty, err)
	}
}
