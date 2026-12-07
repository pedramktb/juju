// Copyright 2026 Canonical Ltd.
// Licensed under the AGPLv3, see LICENCE file for details.

package storage

import (
	"context"

	"github.com/juju/errors"
	"github.com/juju/gnuflag"
	"github.com/juju/names/v6"

	"github.com/juju/juju/api/client/application"
	jujucmd "github.com/juju/juju/cmd"
	"github.com/juju/juju/cmd/cmd"
	"github.com/juju/juju/cmd/modelcmd"
	corestorage "github.com/juju/juju/core/storage"
)

const applicationStorageCommandDoc = `
Displays the storage directives configured for an application in the selected
model.

When only an application name is provided, all persisted storage directives for
the application are displayed, ordered by storage name. When a storage name is
also provided, only the directive for that storage is displayed.

The default table shows each directive's storage name, pool, human-readable
size and count. In ` + "`json`" + ` and ` + "`yaml`" + `, the storage names are
the keys and sizes are reported in MiB. If the application has no storage
directives, tabular output reports that none exist without writing a table,
while ` + "`json`" + ` and ` + "`yaml`" + ` write ` + "`{}`" + `.

This command is read-only and does not allocate or resize storage.

Further reading:

- https://canonical.com/juju/docs/juju-cli/latest/reference/storage/
`

const applicationStorageCommandExample = `
Display all storage directives for an application:

    juju application-storage postgresql

Display a single storage directive by storage name:

    juju application-storage postgresql pgdata

Display storage directives in JSON format for a specific model:

    juju application-storage -m mymodel postgresql --format json
`

// ApplicationStorageAPI defines the application API client methods used by the
// application-storage command.
type ApplicationStorageAPI interface {
	Close() error
	GetApplicationStorageDirectives(
		ctx context.Context,
		applicationName string,
	) ([]application.ApplicationStorageDirective, error)
	GetApplicationStorageDirectiveByName(
		ctx context.Context,
		applicationName string,
		storageName corestorage.Name,
	) (application.ApplicationStorageDirective, error)
}

// ApplicationStorageDirectiveInfo defines the serialisation behaviour of an
// application storage directive.
type ApplicationStorageDirectiveInfo struct {
	Pool  string `yaml:"pool" json:"pool"`
	Size  uint64 `yaml:"size" json:"size"`
	Count uint32 `yaml:"count" json:"count"`
}

// NewApplicationStorageCommand returns a command that displays storage
// directives configured for an application.
func NewApplicationStorageCommand() cmd.Command {
	c := &applicationStorageCommand{}
	c.newAPIFunc = func(ctx context.Context) (ApplicationStorageAPI, error) {
		root, err := c.NewAPIRoot(ctx)
		if err != nil {
			return nil, errors.Trace(err)
		}
		return application.NewClient(root), nil
	}
	return modelcmd.Wrap(c)
}

// applicationStorageCommand displays persisted storage directives for an
// application.
type applicationStorageCommand struct {
	modelcmd.ModelCommandBase
	out             cmd.Output
	applicationName string
	storageName     corestorage.Name
	newAPIFunc      func(ctx context.Context) (ApplicationStorageAPI, error)
}

// Info implements Command.Info.
func (c *applicationStorageCommand) Info() *cmd.Info {
	return jujucmd.Info(&cmd.Info{
		Name:     "application-storage",
		Args:     "<application> [<storage-name>]",
		Purpose:  "Displays storage directives for an application.",
		Doc:      applicationStorageCommandDoc,
		Examples: applicationStorageCommandExample,
		SeeAlso: []string{
			"add-storage",
			"show-storage",
			"storage",
			"storage-pools",
		},
	})
}

// SetFlags implements Command.SetFlags.
func (c *applicationStorageCommand) SetFlags(f *gnuflag.FlagSet) {
	c.ModelCommandBase.SetFlags(f)
	c.out.AddFlags(f, "tabular", map[string]cmd.Formatter{
		"yaml":    cmd.FormatYaml,
		"json":    cmd.FormatJson,
		"tabular": formatApplicationStorageDirectivesTabular,
	})
}

// Init implements Command.Init.
func (c *applicationStorageCommand) Init(args []string) error {
	if len(args) == 0 {
		return errors.New("no application name specified")
	}
	if !names.IsValidApplication(args[0]) {
		return errors.NotValidf("application name %q", args[0])
	}
	c.applicationName = args[0]

	if len(args) == 1 {
		return nil
	}

	storageName, err := corestorage.ParseName(args[1])
	if err != nil {
		return errors.NotValidf("storage name %q", args[1])
	}
	c.storageName = storageName

	return cmd.CheckEmpty(args[2:])
}

// Run implements Command.Run.
func (c *applicationStorageCommand) Run(ctx *cmd.Context) error {
	api, err := c.newAPIFunc(ctx)
	if err != nil {
		return errors.Trace(err)
	}
	defer func() { _ = api.Close() }()

	var directives []application.ApplicationStorageDirective
	if c.storageName != "" {
		directive, err := api.GetApplicationStorageDirectiveByName(
			ctx, c.applicationName, c.storageName,
		)
		if err != nil {
			return errors.Trace(err)
		}
		directives = []application.ApplicationStorageDirective{directive}
	} else {
		directives, err = api.GetApplicationStorageDirectives(
			ctx, c.applicationName,
		)
		if err != nil {
			return errors.Trace(err)
		}
	}

	if len(directives) == 0 && c.out.Name() == "tabular" {
		ctx.Infof("No storage directives to display.")
		return nil
	}

	return c.out.Write(ctx, formatApplicationStorageDirectives(directives))
}

func formatApplicationStorageDirectives(
	directives []application.ApplicationStorageDirective,
) map[string]ApplicationStorageDirectiveInfo {
	formatted := make(map[string]ApplicationStorageDirectiveInfo, len(directives))
	for _, directive := range directives {
		formatted[directive.Name.String()] = ApplicationStorageDirectiveInfo{
			Pool:  directive.Pool,
			Size:  directive.SizeMiB,
			Count: directive.Count,
		}
	}
	return formatted
}
