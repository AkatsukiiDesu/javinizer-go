package workflow

import (
	"context"

	"github.com/javinizer/javinizer-go/internal/organizer"
)

type linkModeResolver interface {
	ConcreteLinkMode(context.Context, organizer.OrganizeCmd) organizer.LinkMode
}

// resolveLinkMode fixes the link mode at the start of an apply. Staging, history
// and publication all branch on it, so "auto", "copy" and the configured default
// must never reach them.
func (o *applyOrchImpl) resolveLinkMode(ctx context.Context, cmd ApplyCmd) ApplyCmd {
	resolver, ok := o.organizer.(linkModeResolver)
	if !ok || cmd.Organize.Skip {
		return cmd
	}
	cmd.Organize.LinkMode = resolver.ConcreteLinkMode(ctx, organizer.OrganizeCmd{
		Match:           cmd.Match,
		Movie:           cmd.Movie,
		DestDir:         cmd.DestPath,
		ForceUpdate:     cmd.Organize.ForceUpdate,
		MoveFiles:       cmd.Organize.MoveFiles,
		LinkMode:        cmd.Organize.LinkMode,
		DryRun:          cmd.DryRun,
		OperationMode:   cmd.OperationMode,
		ForceRenameFile: cmd.Organize.ForceRenameFile,
	})
	return cmd
}

// explicitLinkMode returns the resolved mode for the organizer, which resolves
// again. There an empty mode means "unset" and takes the configured default, so
// a resolved copy is passed as an explicit one.
func explicitLinkMode(org any, cmd ApplyCmd) organizer.LinkMode {
	if _, ok := org.(linkModeResolver); ok && !cmd.Organize.MoveFiles && cmd.Organize.LinkMode == organizer.LinkModeNone {
		return organizer.LinkModeCopy
	}
	return cmd.Organize.LinkMode
}
