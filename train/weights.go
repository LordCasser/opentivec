package train

import (
	"maps"
	"math"
	"slices"

	"github.com/yaklang/opentivec/fingerprint"
)

const (
	defaultMinWeightSamples = 20
	defaultMinFeatureWeight = 0.05
)

// WeightConfig configures offline unsupervised feature stability and distinctiveness calibration.
type WeightConfig struct {
	BaseProfile *fingerprint.Profile
	MinSamples  int
	MinWeight   float64
}

// FeatureReport summarizes offline stability, fleet distinctiveness, and calibrated weight for one feature.
type FeatureReport struct {
	Prior           float64 `json:"prior"`
	Stability       float64 `json:"stability"`
	Distinctiveness float64 `json:"distinctiveness"`
	Observations    int     `json:"observations"`
	Pairs           int     `json:"pairs"`
	Weight          float64 `json:"weight"`
}

// CalibrateFeatureWeights estimates per-feature same-device stability and fleet-wide
// normalized Shannon entropy from ds, smoothly blending with BaseProfile prior weights.
func CalibrateFeatureWeights(ds *Dataset, cfg WeightConfig) (map[string]float64, map[string]FeatureReport) {
	base := normalizeBaseProfile(cfg.BaseProfile)
	minSamples := cfg.MinSamples
	if minSamples <= 0 {
		minSamples = defaultMinWeightSamples
	}
	minWeight := cfg.MinWeight
	if minWeight <= 0 {
		minWeight = defaultMinFeatureWeight
	}

	maxBase := 1.0
	for _, w := range base.Weights {
		if float64(w) > maxBase {
			maxBase = float64(w)
		}
	}

	type accum struct {
		prior   float64
		counts  map[string]int
		obs     int
		matches int
		pairs   int
	}
	stats := make(map[string]*accum, len(base.Weights))
	for code, w := range base.Weights {
		if w <= 0 {
			continue
		}
		stats[code] = &accum{
			prior:  float64(w),
			counts: make(map[string]int),
		}
	}

	if ds != nil {
		for _, feats := range ds.Observations {
			for code, digest := range feats {
				if digest == "" {
					continue
				}
				if st, ok := stats[code]; ok {
					st.counts[digest]++
					st.obs++
				}
			}
		}
		for _, pair := range ds.StabilityPairs {
			a, b := pair[0], pair[1]
			for code, va := range a {
				vb, ok := b[code]
				if !ok || va == "" || vb == "" {
					continue
				}
				if st, exists := stats[code]; exists {
					st.pairs++
					if va == vb {
						st.matches++
					}
				}
			}
		}
	}

	weights := make(map[string]float64, len(stats))
	reports := make(map[string]FeatureReport, len(stats))
	for code, st := range stats {
		priorStab := clampFloat(st.prior/maxBase, 0.1, 1.0)
		stab := priorStab
		if st.pairs > 0 {
			stab = float64(st.matches) / float64(st.pairs)
		}
		stabBlend := min(1.0, float64(st.pairs)/float64(minSamples))
		effStab := (1.0-stabBlend)*priorStab + stabBlend*stab

		dist := exactNormalizedEntropy(st.counts, st.obs)
		distBlend := min(1.0, float64(st.obs)/float64(minSamples))
		learned := effStab * dist * maxBase
		w := max(minWeight, (1.0-distBlend)*st.prior+distBlend*learned)

		weights[code] = w
		reports[code] = FeatureReport{
			Prior:           st.prior,
			Stability:       stab,
			Distinctiveness: dist,
			Observations:    st.obs,
			Pairs:           st.pairs,
			Weight:          w,
		}
	}

	return weights, reports
}

func exactNormalizedEntropy(counts map[string]int, total int) float64 {
	if total <= 1 || len(counts) <= 1 {
		return 0
	}
	vals := make([]int, 0, len(counts))
	for _, c := range counts {
		if c > 0 {
			vals = append(vals, c)
		}
	}
	if len(vals) <= 1 {
		return 0
	}
	slices.Sort(vals)
	n := float64(total)
	var h float64
	for _, c := range vals {
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	hMax := math.Log2(n)
	if hMax <= 0 {
		return 0
	}
	return clampFloat(h/hMax, 0, 1)
}

func normalizeBaseProfile(p *fingerprint.Profile) *fingerprint.Profile {
	def := fingerprint.DefaultBrowserProfile()
	if p == nil {
		return def
	}
	out := *p
	if len(out.Weights) == 0 {
		out.Weights = maps.Clone(def.Weights)
	} else {
		clean := make(map[string]int, len(out.Weights))
		for k, v := range out.Weights {
			if v > 0 {
				clean[k] = v
			}
		}
		out.Weights = clean
	}
	if out.SameThreshold <= 0 {
		out.SameThreshold = def.SameThreshold
	}
	if out.StableWeight <= 0 {
		out.StableWeight = def.StableWeight
	}
	if out.MinStableEqual <= 0 {
		out.MinStableEqual = def.MinStableEqual
	}
	if out.MinCommon <= 0 {
		out.MinCommon = def.MinCommon
	}
	if out.ChurnThreshold <= 0 {
		out.ChurnThreshold = def.ChurnThreshold
	}
	if out.FeatureHexChars <= 0 {
		out.FeatureHexChars = def.FeatureHexChars
	}
	return &out
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
