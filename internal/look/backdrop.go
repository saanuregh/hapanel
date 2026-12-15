package look

// Sky identifies the ambient page backdrop state.
type Sky int

const (
	SkyNight Sky = iota
	SkySunrise
	SkyDay
	SkyCloudy
	SkyRain
	SkySunset
)

const (
	twilightMin = -6.0
	twilightMax = 10.0
)

// IsNight reports whether it is nighttime from sun.sun (elevation < twilightMin
// or state == "below_horizon") or the local hour fallback (hour < 6 || hour >= 18).
func IsNight(sun *EntityInfo, hour int) bool {
	if elevation, hasElev := sun.Number("elevation"); hasElev {
		return elevation < twilightMin
	}
	if sun != nil {
		return sun.State == "below_horizon"
	}
	return hour < 6 || hour >= 18
}

// BackdropSky chooses the page backdrop from the weather condition, sun.sun,
// and local hour (fallback when sun.sun is absent). Priority: Rain > Night > Cloudy > Twilight > Day.
func BackdropSky(condition string, sun *EntityInfo, hour int) Sky {
	elevation, hasElev := sun.Number("elevation")
	rising, hasRising := sun.Bool("rising")
	night := IsNight(sun, hour)

	var weatherSky Sky
	hasWeather := false
	switch condition {
	case "rainy", "pouring", "lightning", "lightning-rainy", "hail", "snowy-rainy":
		weatherSky = SkyRain
		hasWeather = true
	case "cloudy", "fog", "snowy", "windy", "windy-variant", "exceptional":
		weatherSky = SkyCloudy
		hasWeather = true
	}

	if hasWeather && weatherSky == SkyRain {
		return SkyRain
	}
	if night {
		return SkyNight
	}
	if hasWeather {
		return weatherSky
	}
	if hasElev && elevation >= twilightMin && elevation < twilightMax {
		isRising := hour < 12
		if hasRising {
			isRising = rising
		}
		if isRising {
			return SkySunrise
		}
		return SkySunset
	}
	return SkyDay
}

// SkyColors returns the backdrop's top, middle, and top-glow RGB colours.
func SkyColors(sky Sky) (top, middle, glow RGB) {
	switch sky {
	case SkyNight:
		return 0x111a3a, 0x0b1128, 0x3b3f8a
	case SkySunrise:
		return 0x3a2544, 0x231a33, 0xc06070
	case SkyDay:
		return 0x1f3556, 0x15223a, 0x4a7ac0
	case SkyCloudy:
		return 0x2b2f38, 0x1c1f26, 0x3a3f4a
	case SkyRain:
		return 0x1c2a30, 0x141c21, 0x2f4a5a
	case SkySunset:
		return 0x45261f, 0x2c1a22, 0xd0703a
	default:
		return 0x1f3556, 0x15223a, 0x4a7ac0
	}
}
