package organizer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/javinizer/javinizer-go/internal/logging"
	"github.com/javinizer/javinizer-go/internal/operationmode"
)

// LinkMode selects how organized files reference their source (copy, hard link, or soft link).
type LinkMode string

// LinkMode values selecting how organized files link to their source. Requests
// may carry any of them; ConcreteLinkMode reduces them to hard, soft or none
// before anything executes.
const (
	// LinkModeNone is the zero value: an unset request, and a plain copy once concrete.
	LinkModeNone LinkMode = ""
	// LinkModeCopy requests a plain copy even when the configured default links.
	LinkModeCopy LinkMode = "none"
	LinkModeHard LinkMode = "hard"
	LinkModeSoft LinkMode = "soft"
	// LinkModeAuto requests a hard link where the destination supports one, else a copy.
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

// linkProbeSeq keeps concurrent probe names unique within a process.
var linkProbeSeq atomic.Uint64

// ConcreteLinkMode turns the requested link mode into the one to execute:
// LinkModeHard, LinkModeSoft, or LinkModeNone (copy, or linking does not apply).
// An unset request takes the configured default in organize-mode copies, and
// "auto" is decided here, up front, because callers journal their recovery
// intent by link mode before any file is published.
func (o *Organizer) ConcreteLinkMode(ctx context.Context, cmd OrganizeCmd) LinkMode {
	mode := cmd.LinkMode
	if mode == LinkModeNone {
		operation := cmd.OperationMode
		if operation == "" {
			operation = o.config.OperationMode
		}
		if cmd.MoveFiles || (operation != "" && operation != operationmode.OperationModeOrganize) {
			return LinkModeNone
		}
		mode = o.config.DefaultLinkMode
	}
	switch mode {
	case LinkModeHard, LinkModeSoft:
		return mode
	case LinkModeAuto:
		if !cmd.MoveFiles && !cmd.DryRun && o.canHardLink(ctx, cmd) {
			return LinkModeHard
		}
	}
	return LinkModeNone
}

// canHardLink reports whether the planned destination can hold a hard link of the
// source, by making (and removing) one in the nearest directory that exists.
func (o *Organizer) canHardLink(ctx context.Context, cmd OrganizeCmd) bool {
	plan, err := o.PlanOrganize(ctx, cmd)
	if err != nil {
		return false // the real organize step reports planning errors
	}
	dir := plan.TargetDir
	for {
		if _, err := o.fs.Stat(dir); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
	probe := filepath.Join(dir, fmt.Sprintf(".javinizer-linkprobe-%d-%d", os.Getpid(), linkProbeSeq.Add(1)))
	if err := o.linker.hardlink(plan.SourcePath, probe); err != nil {
		logging.Debugf("organizer: cannot hard link %s into %s, copying instead: %v", plan.SourcePath, dir, err)
		return false
	}
	if err := o.fs.Remove(probe); err != nil {
		logging.Warnf("organizer: could not remove link probe %s: %v", probe, err)
	}
	return true
}
