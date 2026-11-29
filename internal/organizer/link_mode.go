package organizer

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/javinizer/javinizer-go/internal/fsutil"
)

// LinkMode selects how organized files reference their source (copy, hard link, or soft link).
type LinkMode string

// LinkMode values selecting how organized files link to their source.
const (
	// LinkModeNone is the zero value: no explicit choice was made, so the
	// configured default (output.link_mode) applies. Callers that need to force
	// a plain byte copy use LinkModeCopy.
	LinkModeNone LinkMode = ""
	// LinkModeCopy forces a plain byte copy (CLI/API token "none" or "copy").
	LinkModeCopy LinkMode = "none"
	LinkModeHard LinkMode = "hard"
	LinkModeSoft LinkMode = "soft"
	// LinkModeAuto tries a hard link first and transparently falls back to a
	// byte copy when the destination cannot hold a hard link of the source
	// (different volume, filesystem without hard-link support, link-count limit).
	LinkModeAuto LinkMode = "auto"
)

// ParseLinkMode parses a link mode string (none, copy, hard, soft, auto) and
// returns the corresponding LinkMode. An empty string means "unset" and returns
// LinkModeNone so the configured default can apply.
func ParseLinkMode(raw string) (LinkMode, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	switch normalized {
	case "":
		return LinkModeNone, nil
	case "none", "copy":
		return LinkModeCopy, nil
	case string(LinkModeHard):
		return LinkModeHard, nil
	case string(LinkModeSoft):
		return LinkModeSoft, nil
	case string(LinkModeAuto):
		return LinkModeAuto, nil
	default:
		return LinkModeNone, fmt.Errorf("invalid link mode %q (expected one of: none, copy, hard, soft, auto)", raw)
	}
}

// IsValid reports whether the LinkMode is one of the known modes.
func (m LinkMode) IsValid() bool {
	switch m {
	case LinkModeNone, LinkModeCopy, LinkModeHard, LinkModeSoft, LinkModeAuto:
		return true
	default:
		return false
	}
}

// IsCopy reports whether the mode results in a plain byte copy (unset or explicit copy).
func (m LinkMode) IsCopy() bool {
	return m == LinkModeNone || m == LinkModeCopy
}

// effectiveLinkMode resolves an unset per-command mode to the configured default.
// An unset configured default is a plain copy, preserving behavior for callers
// that build an organizer.Config by hand.
func effectiveLinkMode(cmdMode, configDefault LinkMode) LinkMode {
	if cmdMode != LinkModeNone {
		return cmdMode
	}
	if configDefault == LinkModeNone || !configDefault.IsValid() {
		return LinkModeCopy
	}
	return configDefault
}

// autoLinkFallsBack reports whether a failed hard-link install should be retried
// as a plain copy: only in "auto" mode, only for errors that mean the destination
// cannot hold a hard link of the source (different volume, no hard-link support,
// link-count ceiling, or a path the OS cannot see at all), and never once a
// publish may have landed (ErrPublishCompleted) — a landed link must not be
// followed by a second install.
func autoLinkFallsBack(mode LinkMode, err error) bool {
	if mode != LinkModeAuto || err == nil {
		return false
	}
	if errors.Is(err, fsutil.ErrPublishCompleted) {
		return false
	}
	return isHardlinkFallbackError(err) || errors.Is(err, os.ErrNotExist)
}
