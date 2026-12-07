// Copyright 2026 Canonical Ltd.
// Licensed under the AGPLv3, see LICENCE file for details.

package storage_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/juju/errors"
	"github.com/juju/gnuflag"
	"github.com/juju/tc"
	goyaml "gopkg.in/yaml.v2"

	"github.com/juju/juju/api/client/application"
	"github.com/juju/juju/api/jujuclient"
	"github.com/juju/juju/cmd/cmd"
	"github.com/juju/juju/cmd/cmd/cmdtesting"
	"github.com/juju/juju/cmd/juju/storage"
	"github.com/juju/juju/cmd/modelcmd"
	corestorage "github.com/juju/juju/core/storage"
)

type applicationStorageSuite struct {
	SubStorageSuite
	mockAPI   *mockApplicationStorageAPI
	newAPIErr error
	apiOpened int
}

func TestApplicationStorageSuite(t *testing.T) {
	tc.Run(t, &applicationStorageSuite{})
}

func (s *applicationStorageSuite) SetUpTest(c *tc.C) {
	s.SubStorageSuite.SetUpTest(c)

	s.mockAPI = &mockApplicationStorageAPI{}
	s.newAPIErr = nil
	s.apiOpened = 0
}

func (s *applicationStorageSuite) newCommand() modelcmd.ModelCommand {
	return storage.NewApplicationStorageCommandForTest(
		func(ctx context.Context) (storage.ApplicationStorageAPI, error) {
			s.apiOpened++
			if s.newAPIErr != nil {
				return nil, s.newAPIErr
			}
			return s.mockAPI, nil
		},
		s.store,
	)
}

func (s *applicationStorageSuite) runApplicationStorage(
	c *tc.C,
	args ...string,
) (*cmd.Context, error) {
	return cmdtesting.RunCommand(c, s.newCommand(), args...)
}

func (s *applicationStorageSuite) TestAllDirectivesTabular(c *tc.C) {
	// Return directives out of order to confirm the CLI enforces deterministic
	// ordering by storage name.
	s.mockAPI.directives = []application.ApplicationStorageDirective{
		{
			Name:    "logs",
			Pool:    "legacy_pool",
			SizeMiB: 2048,
			Count:   2,
		},
		{
			Name:    "archive",
			Pool:    "my-loop",
			SizeMiB: 1024,
			Count:   0,
		},
		{
			Name:    "cache",
			Pool:    "tmpfs",
			SizeMiB: 512,
			Count:   1,
		},
	}

	ctx, err := s.runApplicationStorage(c, "kafka")
	c.Assert(err, tc.ErrorIsNil)

	c.Check(s.mockAPI.closed, tc.IsTrue)
	c.Check(s.mockAPI.getAllApps, tc.DeepEquals, []string{"kafka"})
	c.Check(s.mockAPI.getByNameCalls, tc.HasLen, 0)
	c.Check(cmdtesting.Stderr(ctx), tc.Equals, "")
	c.Check(cmdtesting.Stdout(ctx), tc.Equals, `
Storage  Pool         Size     Count
archive  my-loop      1.0 GiB  0
cache    tmpfs        512 MiB  1
logs     legacy_pool  2.0 GiB  2
`[1:])
}

func (s *applicationStorageSuite) TestAllDirectivesYAML(c *tc.C) {
	s.mockAPI.directives = []application.ApplicationStorageDirective{
		{
			Name:    "logs",
			Pool:    "legacy_pool",
			SizeMiB: 2048,
			Count:   2,
		},
		{
			Name:    "archive",
			Pool:    "my-loop",
			SizeMiB: 1024,
			Count:   0,
		},
	}

	ctx, err := s.runApplicationStorage(c, "kafka", "--format", "yaml")
	c.Assert(err, tc.ErrorIsNil)

	c.Check(s.mockAPI.closed, tc.IsTrue)
	c.Check(cmdtesting.Stderr(ctx), tc.Equals, "")
	stdout := cmdtesting.Stdout(ctx)
	c.Check(stdout, tc.Equals, `
archive:
  pool: my-loop
  size: 1024
  count: 0
logs:
  pool: legacy_pool
  size: 2048
  count: 2
`[1:])

	var decoded map[string]storage.ApplicationStorageDirectiveInfo
	err = goyaml.Unmarshal([]byte(stdout), &decoded)
	c.Assert(err, tc.ErrorIsNil)
	c.Check(decoded, tc.DeepEquals, map[string]storage.ApplicationStorageDirectiveInfo{
		"archive": {Pool: "my-loop", Size: 1024, Count: 0},
		"logs":    {Pool: "legacy_pool", Size: 2048, Count: 2},
	})
}

func (s *applicationStorageSuite) TestAllDirectivesJSON(c *tc.C) {
	s.mockAPI.directives = []application.ApplicationStorageDirective{
		{
			Name:    "logs",
			Pool:    "legacy_pool",
			SizeMiB: 2048,
			Count:   2,
		},
		{
			Name:    "archive",
			Pool:    "my-loop",
			SizeMiB: 1024,
			Count:   0,
		},
	}

	ctx, err := s.runApplicationStorage(c, "kafka", "--format", "json")
	c.Assert(err, tc.ErrorIsNil)

	c.Check(s.mockAPI.closed, tc.IsTrue)
	c.Check(cmdtesting.Stderr(ctx), tc.Equals, "")
	stdout := cmdtesting.Stdout(ctx)
	c.Check(
		stdout,
		tc.Equals,
		`{"archive":{"pool":"my-loop","size":1024,"count":0},"logs":{"pool":"legacy_pool","size":2048,"count":2}}`+"\n",
	)

	var decoded map[string]storage.ApplicationStorageDirectiveInfo
	err = json.Unmarshal([]byte(stdout), &decoded)
	c.Assert(err, tc.ErrorIsNil)
	c.Check(decoded, tc.DeepEquals, map[string]storage.ApplicationStorageDirectiveInfo{
		"archive": {Pool: "my-loop", Size: 1024, Count: 0},
		"logs":    {Pool: "legacy_pool", Size: 2048, Count: 2},
	})
}

func (s *applicationStorageSuite) TestSingleDirectiveSelector(c *tc.C) {
	s.mockAPI.directive = application.ApplicationStorageDirective{
		Name:    "archive",
		Pool:    "my-loop",
		SizeMiB: 512,
		Count:   0,
	}

	tcs := []struct {
		name           string
		args           []string
		expectedStdout string
	}{
		{
			name: "tabular",
			args: []string{"kafka", "archive"},
			expectedStdout: `
Storage  Pool     Size     Count
archive  my-loop  512 MiB  0
`[1:],
		},
		{
			name: "yaml",
			args: []string{"kafka", "archive", "--format", "yaml"},
			expectedStdout: `
archive:
  pool: my-loop
  size: 512
  count: 0
`[1:],
		},
		{
			name:           "json",
			args:           []string{"kafka", "archive", "--format", "json"},
			expectedStdout: `{"archive":{"pool":"my-loop","size":512,"count":0}}` + "\n",
		},
	}

	for _, test := range tcs {
		c.Logf("case: %s", test.name)
		s.mockAPI.closed = false
		s.mockAPI.getAllApps = nil
		s.mockAPI.getByNameCalls = nil

		ctx, err := s.runApplicationStorage(c, test.args...)
		c.Assert(err, tc.ErrorIsNil)
		c.Check(s.mockAPI.closed, tc.IsTrue)
		c.Check(s.mockAPI.getAllApps, tc.HasLen, 0)
		c.Check(s.mockAPI.getByNameCalls, tc.DeepEquals, []getByNameCall{
			{applicationName: "kafka", storageName: "archive"},
		})
		c.Check(cmdtesting.Stdout(ctx), tc.Equals, test.expectedStdout)
		c.Check(cmdtesting.Stderr(ctx), tc.Equals, "")
	}
}

func (s *applicationStorageSuite) TestEmptyDirectives(c *tc.C) {
	s.mockAPI.directives = []application.ApplicationStorageDirective{}

	ctx, err := s.runApplicationStorage(c, "ubuntu")
	c.Assert(err, tc.ErrorIsNil)
	c.Check(cmdtesting.Stdout(ctx), tc.Equals, "")
	c.Check(cmdtesting.Stderr(ctx), tc.Equals, "No storage directives to display.\n")

	ctx, err = s.runApplicationStorage(c, "ubuntu", "--format", "yaml")
	c.Assert(err, tc.ErrorIsNil)
	c.Check(cmdtesting.Stdout(ctx), tc.Equals, "{}\n")
	c.Check(cmdtesting.Stderr(ctx), tc.Equals, "")

	ctx, err = s.runApplicationStorage(c, "ubuntu", "--format", "json")
	c.Assert(err, tc.ErrorIsNil)
	c.Check(cmdtesting.Stdout(ctx), tc.Equals, "{}\n")
	c.Check(cmdtesting.Stderr(ctx), tc.Equals, "")
}

func (s *applicationStorageSuite) TestModelSelection(c *tc.C) {
	s.store.Models["testing"].Models["admin/other"] = jujuclient.ModelDetails{}
	s.store.Controllers["other-ctrl"] = jujuclient.ControllerDetails{}
	s.store.Accounts["other-ctrl"] = jujuclient.AccountDetails{User: "admin"}
	s.store.Models["other-ctrl"] = &jujuclient.ControllerModels{
		Models: map[string]jujuclient.ModelDetails{
			"admin/prod": {},
		},
		CurrentModel: "admin/prod",
	}

	tcs := []struct {
		name               string
		args               []string
		expectedController string
		expectedModel      string
	}{
		{
			name:               "default model",
			args:               []string{"kafka"},
			expectedController: "testing",
			expectedModel:      "admin/controller",
		},
		{
			name:               "model flag",
			args:               []string{"-m", "other", "kafka"},
			expectedController: "testing",
			expectedModel:      "other",
		},
		{
			name:               "qualified model flag",
			args:               []string{"--model", "other-ctrl:prod", "kafka"},
			expectedController: "other-ctrl",
			expectedModel:      "prod",
		},
	}

	for _, test := range tcs {
		c.Logf("case: %s", test.name)
		command := s.newCommand()
		_, err := cmdtesting.RunCommand(c, command, test.args...)
		c.Assert(err, tc.ErrorIsNil)

		controller, err := command.ControllerName()
		c.Assert(err, tc.ErrorIsNil)
		c.Check(controller, tc.Equals, test.expectedController)

		modelID, err := command.ModelIdentifier()
		c.Assert(err, tc.ErrorIsNil)
		c.Check(modelID, tc.Equals, test.expectedModel)
	}
}

func (s *applicationStorageSuite) TestOutputToFile(c *tc.C) {
	s.mockAPI.directives = []application.ApplicationStorageDirective{
		{
			Name:    "data",
			Pool:    "loop",
			SizeMiB: 1024,
			Count:   1,
		},
	}

	outPath := filepath.Join(c.MkDir(), "directives.json")
	ctx, err := s.runApplicationStorage(
		c, "postgresql", "--format", "json", "--output", outPath,
	)
	c.Assert(err, tc.ErrorIsNil)
	c.Check(cmdtesting.Stdout(ctx), tc.Equals, "")

	contents, err := os.ReadFile(outPath)
	c.Assert(err, tc.ErrorIsNil)
	c.Check(
		string(contents),
		tc.Equals,
		`{"data":{"pool":"loop","size":1024,"count":1}}`+"\n",
	)
}

func (s *applicationStorageSuite) TestInitValidationErrors(c *tc.C) {
	tcs := []struct {
		name      string
		args      []string
		errMatch  string
		errTarget error
	}{
		{
			name:     "missing application name",
			args:     nil,
			errMatch: "no application name specified",
		},
		{
			name:      "invalid application name",
			args:      []string{"INVALID_APP!"},
			errMatch:  `application name "INVALID_APP!" not valid`,
			errTarget: errors.NotValid,
		},
		{
			name:      "unit name instead of application",
			args:      []string{"kafka/0"},
			errMatch:  `application name "kafka/0" not valid`,
			errTarget: errors.NotValid,
		},
		{
			name:      "update syntax as application name",
			args:      []string{"data=10G"},
			errMatch:  `application name "data=10G" not valid`,
			errTarget: errors.NotValid,
		},
		{
			name:      "invalid storage name",
			args:      []string{"kafka", "BAD/NAME"},
			errMatch:  `storage name "BAD/NAME" not valid`,
			errTarget: errors.NotValid,
		},
		{
			name:      "storage instance ID instead of storage name",
			args:      []string{"kafka", "data/0"},
			errMatch:  `storage name "data/0" not valid`,
			errTarget: errors.NotValid,
		},
		{
			name:      "update syntax as storage name rejected",
			args:      []string{"kafka", "data=10G"},
			errMatch:  `storage name "data=10G" not valid`,
			errTarget: errors.NotValid,
		},
		{
			name:      "empty storage name",
			args:      []string{"kafka", ""},
			errMatch:  `storage name "" not valid`,
			errTarget: errors.NotValid,
		},
		{
			name:     "too many arguments",
			args:     []string{"kafka", "data", "extra"},
			errMatch: `unrecognized args: \["extra"\]`,
		},
		{
			name:     "unknown output format",
			args:     []string{"kafka", "--format", "xml"},
			errMatch: `invalid value "xml" for option --format: unknown format "xml"`,
		},
	}

	for _, test := range tcs {
		c.Logf("case: %s", test.name)
		s.apiOpened = 0

		_, err := s.runApplicationStorage(c, test.args...)
		c.Assert(err, tc.ErrorMatches, test.errMatch)
		if test.errTarget != nil {
			c.Check(err, tc.ErrorIs, test.errTarget)
		}
		c.Check(s.apiOpened, tc.Equals, 0)
	}
}

func (s *applicationStorageSuite) TestRunErrors(c *tc.C) {
	tcs := []struct {
		name                   string
		args                   []string
		newAPIErr              error
		apiErr                 error
		expectedErr            error
		expectedMsg            string
		expectAPIClose         bool
		expectedGetAllApps     []string
		expectedGetByNameCalls []getByNameCall
	}{
		{
			name:        "api connection failure",
			args:        []string{"kafka"},
			newAPIErr:   errors.New("cannot connect to controller"),
			expectedMsg: "cannot connect to controller",
		},
		{
			name:               "application not found",
			args:               []string{"missing"},
			apiErr:             errors.NotFoundf(`application "missing"`),
			expectedErr:        errors.NotFound,
			expectedMsg:        `application "missing" not found`,
			expectAPIClose:     true,
			expectedGetAllApps: []string{"missing"},
		},
		{
			name:           "storage directive not found",
			args:           []string{"kafka", "missing"},
			apiErr:         errors.NotFoundf(`storage directive "missing" for application "kafka"`),
			expectedErr:    errors.NotFound,
			expectedMsg:    `storage directive "missing" for application "kafka" not found`,
			expectAPIClose: true,
			expectedGetByNameCalls: []getByNameCall{
				{applicationName: "kafka", storageName: "missing"},
			},
		},
		{
			name:               "unauthorized",
			args:               []string{"kafka"},
			apiErr:             errors.Unauthorizedf("permission denied"),
			expectedErr:        errors.Unauthorized,
			expectedMsg:        "permission denied",
			expectAPIClose:     true,
			expectedGetAllApps: []string{"kafka"},
		},
		{
			name:               "unsupported controller",
			args:               []string{"kafka"},
			apiErr:             errors.NotSupportedf("getting application storage directives on this version of Juju"),
			expectedErr:        errors.NotSupported,
			expectedMsg:        "getting application storage directives on this version of Juju not supported",
			expectAPIClose:     true,
			expectedGetAllApps: []string{"kafka"},
		},
	}

	for _, test := range tcs {
		c.Logf("case: %s", test.name)
		s.newAPIErr = test.newAPIErr
		s.mockAPI.err = test.apiErr
		s.mockAPI.closed = false
		s.mockAPI.getAllApps = nil
		s.mockAPI.getByNameCalls = nil

		ctx, err := s.runApplicationStorage(c, test.args...)
		c.Assert(err, tc.NotNil)
		c.Check(err.Error(), tc.Equals, test.expectedMsg)
		if test.expectedErr != nil {
			c.Check(err, tc.ErrorIs, test.expectedErr)
		}
		c.Check(cmdtesting.Stdout(ctx), tc.Equals, "")
		c.Check(s.mockAPI.closed, tc.Equals, test.expectAPIClose)
		c.Check(s.mockAPI.getAllApps, tc.DeepEquals, test.expectedGetAllApps)
		c.Check(s.mockAPI.getByNameCalls, tc.DeepEquals, test.expectedGetByNameCalls)
	}
}

func (s *applicationStorageSuite) TestHelp(c *tc.C) {
	command := s.newCommand()
	info := command.Info()
	c.Check(info.Name, tc.Equals, "application-storage")
	c.Check(info.Args, tc.Equals, "<application> [<storage-name>]")
	c.Check(info.Purpose, tc.Equals, "Displays storage directives for an application.")
	c.Check(info.SeeAlso, tc.DeepEquals, []string{
		"add-storage",
		"show-storage",
		"storage",
		"storage-pools",
	})

	f := gnuflag.NewFlagSetWithFlagKnownAs(
		info.Name, gnuflag.ContinueOnError, cmd.FlagAlias(command, "option"),
	)
	command.SetFlags(f)
	help := string(info.Help(f))
	c.Check(help, tc.Contains, "Usage: application-storage [options] <application> [<storage-name>]")
	c.Check(help, tc.Contains, "--format")
	c.Check(help, tc.Contains, "-m, --model")
	c.Check(help, tc.Contains, "read-only")
}

type getByNameCall struct {
	applicationName string
	storageName     corestorage.Name
}

type mockApplicationStorageAPI struct {
	directives     []application.ApplicationStorageDirective
	directive      application.ApplicationStorageDirective
	err            error
	closed         bool
	getAllApps     []string
	getByNameCalls []getByNameCall
}

func (m *mockApplicationStorageAPI) Close() error {
	m.closed = true
	return nil
}

func (m *mockApplicationStorageAPI) GetApplicationStorageDirectives(
	_ context.Context,
	applicationName string,
) ([]application.ApplicationStorageDirective, error) {
	m.getAllApps = append(m.getAllApps, applicationName)
	if m.err != nil {
		return nil, m.err
	}
	return m.directives, nil
}

func (m *mockApplicationStorageAPI) GetApplicationStorageDirectiveByName(
	_ context.Context,
	applicationName string,
	storageName corestorage.Name,
) (application.ApplicationStorageDirective, error) {
	m.getByNameCalls = append(m.getByNameCalls, getByNameCall{
		applicationName: applicationName,
		storageName:     storageName,
	})
	if m.err != nil {
		return application.ApplicationStorageDirective{}, m.err
	}
	return m.directive, nil
}
