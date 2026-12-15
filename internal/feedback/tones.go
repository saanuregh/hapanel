package feedback

import (
	"math"
	"slices"
)

const audioSampleRate = 48000

// RenderTones synthesizes all 5 UI feedback tones at 48 kHz mono S16LE.
// Base peak levels are scaled by the perceptual quadratic volume curve (vol/100)^2.
func RenderTones(volume uint8) [cueCount][]int16 {
	if volume > 100 {
		volume = 100
	}
	v := float64(volume) / 100.0
	gain := v * v

	var out [cueCount][]int16
	out[CueTap] = quantizeTone(renderSweep(18, 1100, 850, 1.0, 5.0, 0), 0.80, gain)
	out[CueTick] = quantizeTone(renderSweep(12, 750, 750, 1.0, 3.3, 0), 0.50, gain)
	out[CueHold] = quantizeTone(renderSweep(35, 320, 440, 4.0, 12.0, 0), 0.80, gain)

	confirm := slices.Concat(
		renderSweep(45, 587, 587, 3.0, 18.0, 0),
		renderSweep(65, 880, 880, 3.0, 26.0, 0),
	)
	out[CueConfirm] = quantizeTone(confirm, 0.75, gain)

	errTone := slices.Concat(
		renderSweep(70, 330, 330, 3.0, 35.0, 0.15),
		make([]float64, 25*audioSampleRate/1000),
		renderSweep(95, 220, 220, 3.0, 45.0, 0.15),
	)
	out[CueError] = quantizeTone(errTone, 0.95, gain)

	return out
}

func renderSweep(ms int, f0, f1, riseMS, decayTauMS, harmonic2 float64) []float64 {
	n := ms * audioSampleRate / 1000
	buf := make([]float64, n)
	if n <= 1 {
		return buf
	}

	durS := float64(n-1) / audioSampleRate
	riseS := riseMS / 1000.0
	decayTauS := decayTauMS / 1000.0
	fadeS := math.Min(0.002, durS*0.2)

	phase := 0.0
	for i := range n {
		t := float64(i) / audioSampleRate
		frac := t / durS
		freq := f0 + (f1-f0)*frac
		if i > 0 {
			phase += 2 * math.Pi * freq / audioSampleRate
		}

		var env float64
		if riseS > 0 && t < riseS {
			env = 0.5 * (1 - math.Cos(math.Pi*t/riseS))
		} else if decayTauS > 0 {
			env = math.Exp(-(t - riseS) / decayTauS)
		} else {
			env = 1
		}

		// Smooth cosine taper at the end guarantees an exact zero endpoint.
		if rem := durS - t; fadeS > 0 && rem < fadeS {
			env *= 0.5 * (1 - math.Cos(math.Pi*rem/fadeS))
		}

		sample := math.Sin(phase)
		if harmonic2 != 0 {
			sample += harmonic2 * math.Sin(2*phase)
		}
		buf[i] = sample * env
	}
	buf[0] = 0
	buf[n-1] = 0
	return buf
}

func quantizeTone(raw []float64, basePeak, gain float64) []int16 {
	out := make([]int16, len(raw))
	if len(raw) == 0 || gain <= 0 || basePeak <= 0 {
		return out
	}

	maxAbs := 0.0
	for _, s := range raw {
		if a := math.Abs(s); a > maxAbs {
			maxAbs = a
		}
	}
	if maxAbs == 0 {
		return out
	}

	scale := (basePeak * gain * math.MaxInt16) / maxAbs
	for i, s := range raw {
		v := math.Round(s * scale)
		if v > math.MaxInt16 {
			v = math.MaxInt16
		} else if v < -math.MaxInt16 {
			v = -math.MaxInt16
		}
		out[i] = int16(v)
	}
	out[0] = 0
	out[len(out)-1] = 0
	return out
}
