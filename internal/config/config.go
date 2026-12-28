// Package config handles CLI flags, HAPANEL_* environment variables,
// strict TOML config loading, Home Assistant URL normalization, and token reading.
package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

// Version is the application version reported by --version and --help.
var Version = "0.1.0"

const (
	DefaultDayPercent   uint8 = 100
	DefaultNightPercent uint8 = 20
	DefaultAudioVolume  uint8 = 40
	DefaultAudioDevice        = "default"
)

// DeviceKind selects how a hardware device (battery, backlight, or haptics) is resolved.
type DeviceKind int

const (
	DeviceOff DeviceKind = iota
	DeviceAuto
	DevicePath
)

// DeviceSelect represents an auto, off, or explicit device path selection.
type DeviceSelect struct {
	Kind DeviceKind
	Path string
}

// BacklightConfig holds resolved backlight device and brightness targets.
type BacklightConfig struct {
	Device       DeviceSelect
	DayPercent   uint8
	NightPercent uint8
}

// AudioConfig holds resolved audio output device, volume, and night-mute settings.
type AudioConfig struct {
	Device         string
	Volume         uint8
	VolumeExplicit bool
	MuteAtNight    bool
}

// Config is the validated runtime configuration for hapanel.
type Config struct {
	WSURL       string
	TokenFile   string
	Dashboard   string
	Stats       bool
	Battery     DeviceSelect
	Backlight   *BacklightConfig
	Haptics     DeviceSelect
	Audio       *AudioConfig
	ScaleFactor float64
	GPU         bool
	Warnings    []string
}

// ActionKind distinguishes normal execution from --help and --version exits.
type ActionKind int

const (
	ActionRun ActionKind = iota
	ActionHelp
	ActionVersion
)

// CLIAction is the result of parsing CLI arguments and loading configuration.
type CLIAction struct {
	Kind   ActionKind
	Config Config
	Text   string
}

type fileConfig struct {
	URL         *string        `toml:"url"`
	TokenFile   *string        `toml:"token_file"`
	Dashboard   *string        `toml:"dashboard"`
	Stats       *bool          `toml:"stats"`
	Battery     *string        `toml:"battery"`
	Backlight   *fileBacklight `toml:"backlight"`
	Haptics     *string        `toml:"haptics"`
	Audio       *fileAudio     `toml:"audio"`
	ScaleFactor *float64       `toml:"scale_factor"`
	GPU         *bool          `toml:"gpu"`
}

type fileBacklight struct {
	Device       *string `toml:"device"`
	DayPercent   *int    `toml:"day_percent"`
	NightPercent *int    `toml:"night_percent"`
}

type fileAudio struct {
	Device      *string `toml:"device"`
	Volume      *int    `toml:"volume"`
	MuteAtNight *bool   `toml:"mute_at_night"`
}

type cliOverrides struct {
	configPath       *string
	url              *string
	tokenFile        *string
	dashboard        *string
	noStats          bool
	battery          *string
	backlightDevice  *string
	dayPercent       *int
	nightPercent     *int
	haptics          *string
	audioDevice      *string
	audioVolume      *int
	audioMuteAtNight *bool
	scaleFactor      *float64
	gpu              *bool
	help             bool
	version          bool
}

// ParseHAURL normalizes a Home Assistant HTTP(S) or WS(S) URL to a validated WebSocket endpoint URL.
func ParseHAURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("Home Assistant URL is empty")
	}
	for _, r := range trimmed {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '?' || r == '#' {
			return "", fmt.Errorf("invalid Home Assistant URL %q: must not contain whitespace, query, or fragment", trimmed)
		}
	}

	var wsScheme, rest string
	switch {
	case strings.HasPrefix(trimmed, "https://"):
		wsScheme, rest = "wss://", strings.TrimPrefix(trimmed, "https://")
	case strings.HasPrefix(trimmed, "http://"):
		wsScheme, rest = "ws://", strings.TrimPrefix(trimmed, "http://")
	case strings.HasPrefix(trimmed, "wss://"):
		wsScheme, rest = "wss://", strings.TrimPrefix(trimmed, "wss://")
	case strings.HasPrefix(trimmed, "ws://"):
		wsScheme, rest = "ws://", strings.TrimPrefix(trimmed, "ws://")
	default:
		return "", fmt.Errorf("invalid Home Assistant URL %q: expected https://, http://, wss://, or ws://", trimmed)
	}

	authority, path := rest, ""
	if idx := strings.IndexByte(rest, '/'); idx >= 0 {
		authority, path = rest[:idx], rest[idx:]
	}
	if !validAuthority(authority) {
		return "", fmt.Errorf("invalid Home Assistant URL %q: missing host, userinfo not allowed, or bad port", trimmed)
	}

	cleanPath := strings.TrimRight(path, "/")
	wsPath := cleanPath + "/api/websocket"
	if strings.HasSuffix(cleanPath, "/api/websocket") {
		wsPath = cleanPath
	}
	return wsScheme + authority + wsPath, nil
}

// validAuthority mirrors art::base authority validation: non-empty host, no userinfo,
// well-formed bracketed IPv6 literal, and optional uint16 port.
func validAuthority(authority string) bool {
	var host string
	var portStr string
	hasPort := false

	if strings.HasPrefix(authority, "[") {
		var after string
		var ok bool
		host, after, ok = strings.Cut(authority[1:], "]")
		if !ok {
			return false
		}
		if after != "" {
			if !strings.HasPrefix(after, ":") {
				return false
			}
			portStr = after[1:]
			hasPort = true
		}
	} else {
		if idx := strings.LastIndexByte(authority, ':'); idx >= 0 {
			host = authority[:idx]
			portStr = authority[idx+1:]
			hasPort = true
		} else {
			host = authority
		}
	}

	if host == "" || strings.ContainsRune(host, '@') {
		return false
	}
	if hasPort {
		if _, err := strconv.ParseUint(portStr, 10, 16); err != nil {
			return false
		}
	}
	return true
}

// ReadToken reads and trims a token file; rejects missing, unreadable, or empty files without logging bytes.
func ReadToken(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading token file %s: %w", path, err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", fmt.Errorf("token file %s is empty", path)
	}
	return token, nil
}

// LoadProcess loads configuration using the real process arguments, environment, and filesystem.
func LoadProcess() (CLIAction, error) {
	return Load(
		os.Args[1:],
		os.LookupEnv,
		func(path string) bool {
			_, err := os.Stat(path)
			return err == nil
		},
		func(path string) (string, error) {
			b, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			return string(b), nil
		},
	)
}

// Load parses arguments, environment variables, and an optional TOML file into a CLIAction.
func Load(
	args []string,
	getenv func(string) (string, bool),
	exists func(string) bool,
	readFile func(string) (string, error),
) (CLIAction, error) {
	cli, err := parseArgs(args)
	if err != nil {
		return CLIAction{}, err
	}
	if cli.help {
		return CLIAction{Kind: ActionHelp, Text: HelpText()}, nil
	}
	if cli.version {
		return CLIAction{Kind: ActionVersion, Text: VersionText()}, nil
	}

	var configPath string
	switch {
	case cli.configPath != nil:
		configPath = *cli.configPath
	case nonEmptyEnv(getenv, "HAPANEL_CONFIG") != "":
		configPath = nonEmptyEnv(getenv, "HAPANEL_CONFIG")
	default:
		configPath = discoverConfig(getenv, exists)
	}

	var fileCfg fileConfig
	if configPath != "" {
		text, err := readFile(configPath)
		if err != nil {
			return CLIAction{}, fmt.Errorf("reading config %s: %w", configPath, err)
		}
		md, err := toml.Decode(text, &fileCfg)
		if err != nil {
			return CLIAction{}, fmt.Errorf("parsing config %s: %w", configPath, err)
		}
		if undecoded := md.Undecoded(); len(undecoded) > 0 {
			keys := make([]string, len(undecoded))
			for i, k := range undecoded {
				keys[i] = k.String()
			}
			return CLIAction{}, fmt.Errorf("parsing config %s: unknown field(s): %s", configPath, strings.Join(keys, ", "))
		}
	}

	rawURL := firstNonNil(cli.url, nonEmptyEnvPtr(getenv, "HAPANEL_URL"), fileCfg.URL)
	if rawURL == nil {
		return CLIAction{}, errors.New("Home Assistant URL not set (use --url, HAPANEL_URL, or `url` in config.toml)")
	}
	wsURL, err := ParseHAURL(*rawURL)
	if err != nil {
		return CLIAction{}, err
	}

	var credTokenFile *string
	if credDir := nonEmptyEnv(getenv, "CREDENTIALS_DIRECTORY"); credDir != "" {
		p := filepath.Join(credDir, "ha-token")
		credTokenFile = &p
	}
	tokenFilePtr := firstNonNil(cli.tokenFile, nonEmptyEnvPtr(getenv, "HAPANEL_TOKEN_FILE"), fileCfg.TokenFile, credTokenFile)
	if tokenFilePtr == nil {
		return CLIAction{}, errors.New("token file not set (use --token-file, HAPANEL_TOKEN_FILE, `token_file` in config.toml, or systemd LoadCredential=ha-token:...)")
	}
	tokenFile := *tokenFilePtr

	var dashboard string
	if d := firstNonNil(cli.dashboard, nonEmptyEnvPtr(getenv, "HAPANEL_DASHBOARD"), fileCfg.Dashboard); d != nil {
		if strings.TrimSpace(*d) != "" {
			dashboard = *d
		}
	}

	envStats, err := parseEnv(getenv, "HAPANEL_STATS", parseBool)
	if err != nil {
		return CLIAction{}, err
	}
	stats := true
	switch {
	case cli.noStats:
		stats = false
	case envStats != nil:
		stats = *envStats
	case fileCfg.Stats != nil:
		stats = *fileCfg.Stats
	}

	battery := DeviceSelect{Kind: DeviceAuto}
	if raw := firstNonNil(cli.battery, nonEmptyEnvPtr(getenv, "HAPANEL_BATTERY"), fileCfg.Battery); raw != nil {
		battery, err = parseDevice(*raw, "battery")
		if err != nil {
			return CLIAction{}, err
		}
	}

	haptics := DeviceSelect{Kind: DeviceAuto}
	if raw := firstNonNil(cli.haptics, nonEmptyEnvPtr(getenv, "HAPANEL_HAPTICS"), fileCfg.Haptics); raw != nil {
		haptics, err = parseDevice(*raw, "haptics")
		if err != nil {
			return CLIAction{}, err
		}
	}

	envScale, err := parseEnv(getenv, "HAPANEL_SCALE_FACTOR", parseScale)
	if err != nil {
		return CLIAction{}, err
	}
	var scaleFactor float64
	switch {
	case cli.scaleFactor != nil:
		scaleFactor = *cli.scaleFactor
	case envScale != nil:
		scaleFactor = *envScale
	case fileCfg.ScaleFactor != nil:
		v := *fileCfg.ScaleFactor
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return CLIAction{}, fmt.Errorf("invalid scale_factor in config: %v (expected finite number > 0)", v)
		}
		scaleFactor = v
	}

	envGPU, err := parseEnv(getenv, "HAPANEL_GPU", parseBool)
	if err != nil {
		return CLIAction{}, err
	}
	gpu := false
	switch {
	case cli.gpu != nil:
		gpu = *cli.gpu
	case envGPU != nil:
		gpu = *envGPU
	case fileCfg.GPU != nil:
		gpu = *fileCfg.GPU
	}

	envDay, err := parseEnv(getenv, "HAPANEL_DAY_BRIGHTNESS", parsePercent)
	if err != nil {
		return CLIAction{}, err
	}
	envNight, err := parseEnv(getenv, "HAPANEL_NIGHT_BRIGHTNESS", parsePercent)
	if err != nil {
		return CLIAction{}, err
	}
	envBacklight := nonEmptyEnvPtr(getenv, "HAPANEL_BACKLIGHT")

	hasTable := fileCfg.Backlight != nil
	var fileBL fileBacklight
	if fileCfg.Backlight != nil {
		fileBL = *fileCfg.Backlight
	}
	deviceRaw := firstNonNil(cli.backlightDevice, envBacklight, fileBL.Device)
	var deviceOpt *DeviceSelect
	if deviceRaw != nil {
		d, err := parseDevice(*deviceRaw, "backlight")
		if err != nil {
			return CLIAction{}, err
		}
		deviceOpt = &d
	}
	cliBrightnessSet := cli.dayPercent != nil || cli.nightPercent != nil
	dayOpt := firstNonNil(cli.dayPercent, envDay, fileBL.DayPercent)
	nightOpt := firstNonNil(cli.nightPercent, envNight, fileBL.NightPercent)

	var warnings []string
	var backlight *BacklightConfig
	switch {
	case deviceOpt != nil && deviceOpt.Kind == DeviceOff:
		if cliBrightnessSet {
			warnings = append(warnings, "ignoring brightness flags because backlight is off; pass --backlight auto to enable")
		}
	case deviceOpt != nil, hasTable, dayOpt != nil, nightOpt != nil:
		dev := DeviceSelect{Kind: DeviceAuto}
		if deviceOpt != nil {
			dev = *deviceOpt
		}
		bl, err := resolveBacklight(dev, dayOpt, nightOpt)
		if err != nil {
			return CLIAction{}, err
		}
		backlight = &bl
	}

	envAudioVolume, err := parseEnv(getenv, "HAPANEL_AUDIO_VOLUME", parsePercent)
	if err != nil {
		return CLIAction{}, err
	}
	envAudioMute, err := parseEnv(getenv, "HAPANEL_AUDIO_MUTE_AT_NIGHT", parseBool)
	if err != nil {
		return CLIAction{}, err
	}
	envAudioDevice := nonEmptyEnvPtr(getenv, "HAPANEL_AUDIO")

	hasAudioTable := fileCfg.Audio != nil
	var fileAud fileAudio
	if fileCfg.Audio != nil {
		fileAud = *fileCfg.Audio
	}
	audioDeviceRaw := firstNonNil(cli.audioDevice, envAudioDevice, fileAud.Device)
	var audioDeviceOpt *string
	if audioDeviceRaw != nil {
		d, err := parseAudioDevice(*audioDeviceRaw)
		if err != nil {
			return CLIAction{}, err
		}
		audioDeviceOpt = &d
	}
	audioVolumeExplicit := cli.audioVolume != nil || envAudioVolume != nil
	audioOverrideSet := audioVolumeExplicit || cli.audioMuteAtNight != nil || envAudioMute != nil
	audioVolumeOpt := firstNonNil(cli.audioVolume, envAudioVolume, fileAud.Volume)
	audioMuteOpt := firstNonNil(cli.audioMuteAtNight, envAudioMute, fileAud.MuteAtNight)

	var audio *AudioConfig
	switch {
	case audioDeviceOpt != nil && *audioDeviceOpt == "off":
		if audioOverrideSet {
			warnings = append(warnings, "ignoring audio volume/mute settings because audio is off; pass --audio default to enable")
		}
	case audioDeviceOpt != nil, hasAudioTable, audioVolumeOpt != nil, audioMuteOpt != nil:
		dev := DefaultAudioDevice
		if audioDeviceOpt != nil {
			dev = *audioDeviceOpt
		}
		aud, err := resolveAudio(dev, audioVolumeOpt, audioVolumeExplicit, audioMuteOpt)
		if err != nil {
			return CLIAction{}, err
		}
		audio = &aud
	}

	return CLIAction{
		Kind: ActionRun,
		Config: Config{
			WSURL:       wsURL,
			TokenFile:   tokenFile,
			Dashboard:   dashboard,
			Stats:       stats,
			Battery:     battery,
			Backlight:   backlight,
			Haptics:     haptics,
			Audio:       audio,
			ScaleFactor: scaleFactor,
			GPU:         gpu,
			Warnings:    warnings,
		},
	}, nil
}

func resolveAudio(device string, volume *int, volumeExplicit bool, muteAtNight *bool) (AudioConfig, error) {
	vol := int(DefaultAudioVolume)
	if volume != nil {
		vol = *volume
	}
	if vol < 0 || vol > 100 {
		return AudioConfig{}, fmt.Errorf("audio volume must be between 0 and 100 (got %d)", vol)
	}
	mute := true
	if muteAtNight != nil {
		mute = *muteAtNight
	}
	return AudioConfig{
		Device:         device,
		Volume:         uint8(vol),
		VolumeExplicit: volumeExplicit,
		MuteAtNight:    mute,
	}, nil
}

func resolveBacklight(device DeviceSelect, day, night *int) (BacklightConfig, error) {
	var dayPercent, nightPercent int
	switch {
	case day == nil && night == nil:
		dayPercent, nightPercent = int(DefaultDayPercent), int(DefaultNightPercent)
	case day != nil && night == nil:
		dayPercent, nightPercent = *day, *day
	case day == nil && night != nil:
		dayPercent, nightPercent = int(DefaultDayPercent), *night
	default:
		dayPercent, nightPercent = *day, *night
	}
	if dayPercent < 1 || dayPercent > 100 {
		return BacklightConfig{}, fmt.Errorf("day brightness must be between 1 and 100 (got %d)", dayPercent)
	}
	if nightPercent < 0 || nightPercent > 100 {
		return BacklightConfig{}, fmt.Errorf("night brightness must be between 0 and 100 (got %d)", nightPercent)
	}
	if nightPercent > dayPercent {
		return BacklightConfig{}, fmt.Errorf("night brightness (%d%%) cannot exceed day brightness (%d%%)", nightPercent, dayPercent)
	}
	return BacklightConfig{
		Device:       device,
		DayPercent:   uint8(dayPercent),
		NightPercent: uint8(nightPercent),
	}, nil
}

func discoverConfig(getenv func(string) (string, bool), exists func(string) bool) string {
	var base string
	if xdg := nonEmptyEnv(getenv, "XDG_CONFIG_HOME"); xdg != "" {
		base = xdg
	} else if home := nonEmptyEnv(getenv, "HOME"); home != "" {
		base = filepath.Join(home, ".config")
	}
	if base != "" {
		p := filepath.Join(base, "hapanel", "config.toml")
		if exists(p) {
			return p
		}
	}
	const etcPath = "/etc/hapanel/config.toml"
	if exists(etcPath) {
		return etcPath
	}
	return ""
}

func nonEmptyEnv(getenv func(string) (string, bool), key string) string {
	v, ok := getenv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return ""
	}
	return v
}

func nonEmptyEnvPtr(getenv func(string) (string, bool), key string) *string {
	v := nonEmptyEnv(getenv, key)
	if v == "" {
		return nil
	}
	return &v
}

func parseEnv[T any](getenv func(string) (string, bool), key string, parse func(string, string) (T, error)) (*T, error) {
	raw := nonEmptyEnv(getenv, key)
	if raw == "" {
		return nil, nil
	}
	v, err := parse(raw, key)
	if err != nil {
		return nil, err
	}
	return &v, nil
}
