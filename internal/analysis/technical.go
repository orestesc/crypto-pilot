package analysis

import (
	"math"
	"sort"

	"github.com/orestes/crypto-pilot/internal/binance"
)

// FindSupportResistance identifies support and resistance levels from kline data.
// It scans for local minima (support) and maxima (resistance) using a rolling window,
// then clusters nearby levels within the given threshold percentage.
func FindSupportResistance(klines []binance.Kline, window int, clusterThreshold float64) (supports []float64, resistances []float64) {
	if len(klines) < window*2+1 {
		return nil, nil
	}
	if clusterThreshold <= 0 {
		clusterThreshold = 0.01 // 1% default
	}

	var rawSupports, rawResistances []float64

	for i := window; i < len(klines)-window; i++ {
		isLocalMin := true
		isLocalMax := true

		for j := i - window; j <= i+window; j++ {
			if j == i {
				continue
			}
			if klines[j].Low <= klines[i].Low {
				isLocalMin = false
			}
			if klines[j].High >= klines[i].High {
				isLocalMax = false
			}
		}

		if isLocalMin {
			rawSupports = append(rawSupports, klines[i].Low)
		}
		if isLocalMax {
			rawResistances = append(rawResistances, klines[i].High)
		}
	}

	supports = clusterLevels(rawSupports, clusterThreshold)
	resistances = clusterLevels(rawResistances, clusterThreshold)

	sort.Float64s(supports)
	sort.Float64s(resistances)

	// Return up to 3 closest to current price
	if len(supports) > 3 {
		supports = supports[len(supports)-3:]
	}
	if len(resistances) > 3 {
		resistances = resistances[:3]
	}

	return supports, resistances
}

// clusterLevels groups nearby price levels within the threshold percentage
// and returns the average of each cluster.
func clusterLevels(levels []float64, threshold float64) []float64 {
	if len(levels) == 0 {
		return nil
	}

	sort.Float64s(levels)

	var clusters [][]float64
	cluster := []float64{levels[0]}

	for i := 1; i < len(levels); i++ {
		clusterAvg := avg(cluster)
		if math.Abs(levels[i]-clusterAvg)/clusterAvg <= threshold {
			cluster = append(cluster, levels[i])
		} else {
			clusters = append(clusters, cluster)
			cluster = []float64{levels[i]}
		}
	}
	clusters = append(clusters, cluster)

	result := make([]float64, len(clusters))
	for i, c := range clusters {
		result[i] = avg(c)
	}
	return result
}

func avg(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

// DetectTrend determines the market trend using simple moving average crossover.
// It compares a short-period SMA (10) against a long-period SMA (30).
func DetectTrend(klines []binance.Kline) string {
	shortPeriod := 10
	longPeriod := 30

	if len(klines) < longPeriod {
		return "insufficient data"
	}

	shortMA := sma(klines, shortPeriod)
	longMA := sma(klines, longPeriod)

	if shortMA == 0 || longMA == 0 {
		return "sideways"
	}

	diff := (shortMA - longMA) / longMA
	switch {
	case diff > 0.01:
		return "bullish"
	case diff < -0.01:
		return "bearish"
	default:
		return "sideways"
	}
}

// sma computes the simple moving average of closing prices over the last `period` klines.
func sma(klines []binance.Kline, period int) float64 {
	if len(klines) < period {
		return 0
	}
	sum := 0.0
	start := len(klines) - period
	for i := start; i < len(klines); i++ {
		sum += klines[i].Close
	}
	return sum / float64(period)
}
