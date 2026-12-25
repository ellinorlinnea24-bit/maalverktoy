package main

import "math"

// The wood is the case of Gehør's piano, its walnut (internal/piano/
// shader.go there), carried over from the shader number for number. That
// shader is the procedural wood of three.js, set over: examples/jsm/
// materials/WoodNodeMaterial.js. Only the period is new, so the plank
// can lie edge to edge with itself.
//
// The MIT License. Copyright © 2010-2026 three.js authors.
// Permission is hereby granted, free of charge, to any person
// obtaining a copy of this software and associated documentation
// files (the "Software"), to deal in the Software without
// restriction, including without limitation the rights to use, copy,
// modify, merge, publish, distribute, sublicense, and/or sell copies
// of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions: The above
// copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software. THE SOFTWARE IS
// PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED,
// INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT
// SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,
// DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT
// OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
// SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

// A plank, in the log's own units.
const (
	perUnit     = 256.0         // pixels
	logLength   = 2 / fineAlong // the shortest the noise repeats in
	plankHeight = 1.7
	fade        = 0.14 // of the height
)

// plank is where in the log it is sawn. The first is the piano's; both
// keep clear of the bright bands, which would show as a pattern.
type plank struct{ top, depth float64 }

var planks = []plank{{0.6, 0.9}, {-0.9, 1.2}}

// How fast the noise runs along the grain, once warped by n3's scale.
const (
	noiseScale = 2.4
	alongBig   = 0.34
	alongFine  = 0.17
	fineAlong  = alongFine * noiseScale
)

type vec3 [3]float64

func fract(v float64) float64 { return v - math.Floor(v) }

func clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

func smoothstep(a, b, v float64) float64 {
	t := clamp((v-a)/(b-a), 0, 1)
	return t * t * (3 - 2*t)
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func mix(a, b vec3, t float64) vec3 {
	return vec3{lerp(a[0], b[0], t), lerp(a[1], b[1], t),
		lerp(a[2], b[2], t)}
}

// hash3 is three fixed noises for a point, each 0 to 1.
func hash3(p vec3) vec3 {
	x, y, z := fract(p[0]*0.1031), fract(p[1]*0.1030), fract(p[2]*0.0973)
	d := x*(y+33.33) + y*(z+33.33) + z*(x+33.33)
	x, y, z = x+d, y+d, z+d
	return vec3{fract((x + y) * z), fract((x + z) * y), fract((y + z) * x)}
}

// n1 is smooth noise at x, 0 to 1, that repeats after period.
func n1(x, period vec3) float64 {
	var i, f, u vec3
	for k := range x {
		i[k] = math.Floor(x[k])
		f[k] = x[k] - i[k]
		u[k] = f[k] * f[k] * f[k] * (f[k]*(f[k]*6-15) + 10)
	}
	grad := func(a, b, c float64) float64 {
		o, at := vec3{a, b, c}, vec3{}
		for k := range at {
			at[k] = i[k] + o[k]
			at[k] -= math.Floor(at[k]/period[k]) * period[k]
		}
		h := hash3(at)
		return (h[0]*2-1)*(f[0]-a) + (h[1]*2-1)*(f[1]-b) +
			(h[2]*2-1)*(f[2]-c)
	}
	n := lerp(
		lerp(lerp(grad(0, 0, 0), grad(1, 0, 0), u[0]),
			lerp(grad(0, 1, 0), grad(1, 1, 0), u[0]), u[1]),
		lerp(lerp(grad(0, 0, 1), grad(1, 0, 1), u[0]),
			lerp(grad(0, 1, 1), grad(1, 1, 1), u[0]), u[1]), u[2])
	return clamp(n*0.75+0.5, 0, 1)
}

// never is a period so long that nothing repeats.
const never = 1e9

// warp moves p in the log's cross-section by noise.
func warp(p vec3, strength, across, along float64) vec3 {
	q := vec3{across * p[0] * noiseScale, across * p[1] * noiseScale,
		along * p[2] * noiseScale}
	period := vec3{never, never, math.Round(along * noiseScale * logLength)}
	r := math.Hypot(p[0], p[1])
	n := func(x, y, z float64) float64 {
		return (n1(vec3{q[0] + x, q[1] + y, q[2] + z}, period) - 0.5) *
			strength
	}
	return vec3{n(0, 0, 0)*p[0]/r + p[0],
		n(19.1, 33.4, 47.2)*p[1]/r + p[1], p[2]}
}

// softLight mixes b softly over a, as much as t.
func softLight(t float64, a, b vec3) (c vec3) {
	for k := range c {
		scr := 1 - (1-b[k])*(1-a[k])
		c[k] = (1-t)*a[k] + t*((1-a[k])*b[k]*a[k]+a[k]*scr)
	}
	return c
}

// wood is walnut's colour at p in the log.
func wood(p vec3) vec3 {
	const (
		centerSize, bigScale       = 1.07, 0.42
		smallStrength, smallScale  = 0.016, 10.3
		fineStrength, fineScale    = 0.028, 12.7
		ringsPer, bias, variance   = 32.0, 0.08, 0.03
		varianceScale, bark        = 5.5, 0.98
		splotchScale, splotch      = 1.84, 0.97
		splotchAcross, splotchLong = 1.19, 0.05
	)
	dark := vec3{0.192, 0.118, 0.075}
	light := vec3{0.322, 0.204, 0.141}
	endless := vec3{never, never, never}

	center := clamp(math.Hypot(p[0], p[1]), 0, 1) * centerSize
	main := warp(warp(p, center, bigScale, alongBig),
		smallStrength, smallScale, alongFine)
	fine := warp(main, fineStrength, fineScale, alongFine)
	w := math.Hypot(fine[0], fine[1])
	// the rings: a saw's tooth of the distance, its top at bias
	r := fract((n1(vec3{w * varianceScale, 0, 0}, endless)*variance+w)*
		ringsPer) * bark
	sharp := min(clamp(r/bias, 0, 1), clamp((1-r)/(1-bias), 0, 1))
	rings := smoothstep(-1, 1, sharp-0.5)*0.5 + 0.5
	// the splotches: noise round the log and along it
	round := clamp(math.Atan2(fine[1], fine[0])/6.2832+0.5, 0, 1) * 18.85
	blot := func(z float64) float64 {
		return n1(vec3{0.1 * math.Sin(round) * splotchScale,
			splotchAcross * w * splotchScale,
			splotchLong * math.Cos(round) * z *
				splotchScale}, endless)
	}
	detail := lerp(blot(p[2]), blot(p[2]-logLength),
		smoothstep(0.6*logLength, logLength, p[2]))
	base := mix(dark, light, rings)
	// where its pores would be: their mean, nearly white
	base = softLight(0.407, base, vec3{0.9, 0.9, 0.9})
	return softLight(splotch, base, vec3{detail, detail, detail})
}
