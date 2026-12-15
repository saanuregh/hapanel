package view

import "time"

const (
	mediaProgressInterval = time.Second
	refreshInterval       = 60 * time.Second
	statsFirstInterval    = time.Second
	statsRepeatInterval   = 5 * time.Second
	idleDuration          = 60 * time.Second
	restDuration          = 180 * time.Second
	minWatchdogInterval   = time.Second
	volumeHUDDuration     = 1500 * time.Millisecond
)

// DueTimers reports which scheduled deadlines fired at a given tick.
type DueTimers struct {
	Clock         bool
	MediaProgress bool
	Refresh       bool
	Stats         bool
	Idle          bool
	Rest          bool
	Watchdog      bool
	Actions       bool
	VolumeHUD     bool
}

// Scheduler manages all UI-thread deadlines without background goroutines so
// the DRM/SDL loop can compute exact poll timeouts and stay at 0% idle CPU.
type Scheduler struct {
	clockAt time.Time

	mediaActive bool
	mediaAt     time.Time

	refreshAt time.Time

	statsActive bool
	statsAt     time.Time

	idleActive bool
	idleAt     time.Time

	restActive bool
	restAt     time.Time

	watchdogEvery time.Duration
	watchdogAt    time.Time

	actionActive bool
	actionAt     time.Time

	hudActive bool
	hudAt     time.Time
}

// NewScheduler initializes the scheduler anchored at now.
func NewScheduler(now time.Time) *Scheduler {
	s := &Scheduler{
		clockAt:   nextSecondBoundary(now),
		refreshAt: now.Add(refreshInterval),
	}
	s.Touched(now)
	return s
}

func nextSecondBoundary(now time.Time) time.Time {
	return now.Truncate(time.Second).Add(time.Second)
}

// Touched restarts the 60s idle and 180s rest one-shot timers from now.
func (s *Scheduler) Touched(now time.Time) {
	s.idleActive = true
	s.idleAt = now.Add(idleDuration)
	s.restActive = true
	s.restAt = now.Add(restDuration)
}

// SetMediaProgress enables or disables the 1s media progress bar timer.
func (s *Scheduler) SetMediaProgress(active bool, now time.Time) {
	if active == s.mediaActive {
		return
	}
	s.mediaActive = active
	if active {
		s.mediaAt = now.Add(mediaProgressInterval)
	}
}

// SetStatsShown enables (1s first sample, then 5s) or disables host stats polling.
func (s *Scheduler) SetStatsShown(shown bool, now time.Time) {
	if shown == s.statsActive {
		return
	}
	s.statsActive = shown
	if shown {
		s.statsAt = now.Add(statsFirstInterval)
	}
}

// SetWatchdog configures the systemd WATCHDOG=1 heartbeat interval (clamped to >=1s).
// Pass <= 0 to disable.
func (s *Scheduler) SetWatchdog(interval time.Duration, now time.Time) {
	if interval <= 0 {
		s.watchdogEvery = 0
		s.watchdogAt = time.Time{}
		return
	}
	if interval < minWatchdogInterval {
		interval = minWatchdogInterval
	}
	s.watchdogEvery = interval
	s.watchdogAt = now.Add(interval)
}

// SetActionDeadline arms or clears the one-shot deadline for in-flight action transitions.
func (s *Scheduler) SetActionDeadline(active bool, at time.Time) {
	if !active || at.IsZero() {
		s.actionActive = false
		s.actionAt = time.Time{}
		return
	}
	s.actionActive = true
	s.actionAt = at
}

// SetVolumeHUD arms or clears the 1.5s one-shot volume HUD hide deadline.
// Re-arming while already active pushes the deadline forward so repeated rocker
// presses extend the timeout.
func (s *Scheduler) SetVolumeHUD(active bool, now time.Time) {
	if !active {
		s.hudActive = false
		s.hudAt = time.Time{}
		return
	}
	s.hudActive = true
	s.hudAt = now.Add(volumeHUDDuration)
}

// NextDeadline returns the earliest active deadline, or false if none are armed.
func (s *Scheduler) NextDeadline() (time.Time, bool) {
	var best time.Time
	has := false
	consider := func(active bool, at time.Time) {
		if !active || at.IsZero() {
			return
		}
		if !has || at.Before(best) {
			best = at
			has = true
		}
	}
	consider(true, s.clockAt)
	consider(s.mediaActive, s.mediaAt)
	consider(true, s.refreshAt)
	consider(s.statsActive, s.statsAt)
	consider(s.idleActive, s.idleAt)
	consider(s.restActive, s.restAt)
	consider(s.watchdogEvery > 0, s.watchdogAt)
	consider(s.actionActive, s.actionAt)
	consider(s.hudActive, s.hudAt)
	return best, has
}

// NextTimeout returns the duration from now until the next deadline, clamped to >=0.
// Returns -1 if no timers are armed.
func (s *Scheduler) NextTimeout(now time.Time) time.Duration {
	deadline, ok := s.NextDeadline()
	if !ok {
		return -1
	}
	d := deadline.Sub(now)
	if d < 0 {
		return 0
	}
	return d
}

// Due checks which timers have reached or passed now, advances their deadlines,
// and returns the set of fired timers.
func (s *Scheduler) Due(now time.Time) DueTimers {
	var due DueTimers
	if !s.clockAt.IsZero() && !now.Before(s.clockAt) {
		due.Clock = true
		s.clockAt = nextSecondBoundary(now)
	}
	if s.mediaActive && !now.Before(s.mediaAt) {
		due.MediaProgress = true
		s.mediaAt = now.Add(mediaProgressInterval)
	}
	if !s.refreshAt.IsZero() && !now.Before(s.refreshAt) {
		due.Refresh = true
		s.refreshAt = now.Add(refreshInterval)
	}
	if s.statsActive && !now.Before(s.statsAt) {
		due.Stats = true
		s.statsAt = now.Add(statsRepeatInterval)
	}
	if s.idleActive && !now.Before(s.idleAt) {
		due.Idle = true
		s.idleActive = false
	}
	if s.restActive && !now.Before(s.restAt) {
		due.Rest = true
		s.restActive = false
	}
	if s.watchdogEvery > 0 && !now.Before(s.watchdogAt) {
		due.Watchdog = true
		s.watchdogAt = now.Add(s.watchdogEvery)
	}
	if s.actionActive && !now.Before(s.actionAt) {
		due.Actions = true
		s.actionActive = false
	}
	if s.hudActive && !now.Before(s.hudAt) {
		due.VolumeHUD = true
		s.hudActive = false
	}
	return due
}
