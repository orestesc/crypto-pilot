package goal

import "testing"

func TestCalcProgress(t *testing.T) {
	g := Goal{Symbol: "ETH", TargetQty: 1.0, PortionSize: 0.1}
	p := CalcProgress(g, 0.5, 1800)

	if p.Percent != 50 {
		t.Errorf("expected 50%%, got %.1f%%", p.Percent)
	}
	if p.Remaining != 0.5 {
		t.Errorf("expected remaining 0.5, got %f", p.Remaining)
	}
}

func TestCalcProgress_Complete(t *testing.T) {
	g := Goal{Symbol: "ETH", TargetQty: 1.0, PortionSize: 0.1}
	p := CalcProgress(g, 1.0, 1800)

	if p.Percent != 100 {
		t.Errorf("expected 100%%, got %.1f%%", p.Percent)
	}
	if p.Remaining != 0 {
		t.Errorf("expected remaining 0, got %f", p.Remaining)
	}
}

func TestCalcProgress_Exceeded(t *testing.T) {
	g := Goal{Symbol: "ETH", TargetQty: 1.0, PortionSize: 0.1}
	p := CalcProgress(g, 1.5, 1800)

	if p.Percent != 150 {
		t.Errorf("expected 150%%, got %.1f%%", p.Percent)
	}
	if p.Remaining != 0 {
		t.Errorf("expected remaining 0 when exceeded, got %f", p.Remaining)
	}
}

func TestCalcProgress_ZeroTarget(t *testing.T) {
	g := Goal{Symbol: "ETH", TargetQty: 0, PortionSize: 0.1}
	p := CalcProgress(g, 0.5, 1800)

	if p.Percent != 0 {
		t.Errorf("expected 0%% for zero target, got %.1f%%", p.Percent)
	}
}

func TestProgress_String(t *testing.T) {
	g := Goal{Symbol: "ETH", TargetQty: 0.2, PortionSize: 0.01}
	p := CalcProgress(g, 0.05, 1810)

	s := p.String()
	if s == "" {
		t.Error("expected non-empty string")
	}
}
