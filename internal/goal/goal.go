package goal

import "fmt"

type Goal struct {
	Symbol      string  `yaml:"symbol"`
	TargetQty   float64 `yaml:"target_qty"`
	PortionSize float64 `yaml:"portion_size"`
}

type Progress struct {
	Goal       Goal
	CurrentQty float64
	AvgPrice   float64
	Percent    float64
	Remaining  float64
}

func CalcProgress(g Goal, currentQty, avgPrice float64) Progress {
	pct := 0.0
	if g.TargetQty > 0 {
		pct = (currentQty / g.TargetQty) * 100
	}
	remaining := g.TargetQty - currentQty
	if remaining < 0 {
		remaining = 0
	}
	return Progress{
		Goal:       g,
		CurrentQty: currentQty,
		AvgPrice:   avgPrice,
		Percent:    pct,
		Remaining:  remaining,
	}
}

func (p Progress) String() string {
	return fmt.Sprintf("%.4f/%.4f %s (%.1f%% complete, avg $%.2f, remaining %.4f)",
		p.CurrentQty, p.Goal.TargetQty, p.Goal.Symbol,
		p.Percent, p.AvgPrice, p.Remaining)
}
