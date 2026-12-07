// Copyright 2026 Canonical Ltd.
// Licensed under the AGPLv3, see LICENCE file for details.

package storage

import (
	"io"
	"maps"
	"slices"

	"github.com/juju/errors"

	"github.com/juju/juju/core/output"
)

// formatApplicationStorageDirectivesTabular writes a tabular summary of
// application storage directives ordered by storage name.
func formatApplicationStorageDirectivesTabular(
	writer io.Writer,
	value any,
) error {
	directives, ok := value.(map[string]ApplicationStorageDirectiveInfo)
	if !ok {
		return errors.Errorf("expected value of type %T, got %T", directives, value)
	}

	tw := output.TabWriter(writer)
	w := output.Wrapper{TabWriter: tw}
	w.Println("Storage", "Pool", "Size", "Count")
	for _, name := range slices.Sorted(maps.Keys(directives)) {
		directive := directives[name]
		w.Println(
			name,
			directive.Pool,
			humanizeStorageSize(directive.Size),
			directive.Count,
		)
	}
	return tw.Flush()
}
