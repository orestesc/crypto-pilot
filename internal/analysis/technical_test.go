package analysis

import (
	"testing"

	"github.com/orestes/crypto-pilot/internal/binance"
)

func makeKlines(closes []float64) []binance.Kline {
	klines := make([]binance.Kline, len(closes))
	for i, c := range closes {
		klines[i] = binance.Kline{
			Open:  c,
			High:  c + 10,
			Low:   c - 10,
			Close: c,
		}
	}
	return klines
}

func TestDetectTrend_Bullish(t *testing.T) {
	// Create data where short MA > long MA
	// 30 klines: first 20 at 100, last 10 at 200
	closes := make([]float64, 40)
	for i := range closes {
		if i < 30 {
			closes[i] = 100
		} else {
			closes[i] = 200
		}
	}
	klines := makeKlines(closes)
	trend := DetectTrend(klines)
	if trend != "bullish" {
		t.Errorf("expected bullish, got %s", trend)
	}
}

func TestDetectTrend_Bearish(t *testing.T) {
	closes := make([]float64, 40)
	for i := range closes {
		if i < 30 {
			closes[i] = 200
		} else {
			closes[i] = 100
		}
	}
	klines := makeKlines(closes)
	trend := DetectTrend(klines)
	if trend != "bearish" {
		t.Errorf("expected bearish, got %s", trend)
	}
}

func TestDetectTrend_Sideways(t *testing.T) {
	closes := make([]float64, 40)
	for i := range closes {
		closes[i] = 100
	}
	klines := makeKlines(closes)
	trend := DetectTrend(klines)
	if trend != "sideways" {
		t.Errorf("expected sideways, got %s", trend)
	}
}

func TestDetectTrend_InsufficientData(t *testing.T) {
	klines := makeKlines([]float64{100, 200, 300})
	trend := DetectTrend(klines)
	if trend != "insufficient data" {
		t.Errorf("expected 'insufficient data', got %s", trend)
	}
}

func TestFindSupportResistance_BasicPivots(t *testing.T) {
	// Create a V-shape: prices go down then up — the bottom should be support
	// and we need enough data around the window
	closes := []float64{
		100, 98, 95, 92, 90, // declining
		88, 85, 83, 85, 88, // bottom at index 7 (low=73)
		90, 92, 95, 98, 100, // rising
		102, 105, 108, 105, 102, // peak at index 17 (high=118)
		100, 98, 95, 93, 91, // declining again
	}

	klines := make([]binance.Kline, len(closes))
	for i, c := range closes {
		klines[i] = binance.Kline{
			Open:  c,
			High:  c + 10,
			Low:   c - 10,
			Close: c,
		}
	}

	supports, resistances := FindSupportResistance(klines, 3, 0.02)

	if len(supports) == 0 {
		t.Error("expected at least one support level")
	}
	if len(resistances) == 0 {
		t.Error("expected at least one resistance level")
	}
}

func TestFindSupportResistance_TooFewKlines(t *testing.T) {
	klines := makeKlines([]float64{100, 200, 300})
	supports, resistances := FindSupportResistance(klines, 5, 0.01)
	if supports != nil || resistances != nil {
		t.Error("expected nil results for insufficient data")
	}
}

func TestFindSupportResistance_MaxThreeLevels(t *testing.T) {
	// Create many pivot points
	closes := make([]float64, 100)
	for i := range closes {
		// Oscillating pattern creates many pivots
		if i%6 < 3 {
			closes[i] = 100 + float64(i%6)*20
		} else {
			closes[i] = 140 - float64(i%6-3)*20
		}
	}

	klines := make([]binance.Kline, len(closes))
	for i, c := range closes {
		klines[i] = binance.Kline{
			Open:  c,
			High:  c + 5,
			Low:   c - 5,
			Close: c,
		}
	}

	supports, resistances := FindSupportResistance(klines, 2, 0.01)

	if len(supports) > 3 {
		t.Errorf("expected at most 3 support levels, got %d", len(supports))
	}
	if len(resistances) > 3 {
		t.Errorf("expected at most 3 resistance levels, got %d", len(resistances))
	}
}

func TestClusterLevels(t *testing.T) {
	levels := []float64{100.0, 100.5, 101.0, 200.0, 200.5}
	clustered := clusterLevels(levels, 0.01) // 1% threshold

	if len(clustered) != 2 {
		t.Errorf("expected 2 clusters, got %d: %v", len(clustered), clustered)
	}
}

func TestClusterLevels_Empty(t *testing.T) {
	clustered := clusterLevels(nil, 0.01)
	if clustered != nil {
		t.Errorf("expected nil, got %v", clustered)
	}
}
