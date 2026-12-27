package cmd

import (
	"github.com/khueue/armada/internal/update"
	"github.com/khueue/armada/internal/version"
)

// pending updates the repo's folder to this build's, and returns what the user
// has not gone through yet: the moves to a new layout with the last update that
// changed files, and the files that wait for them, which every run finds again.
// In a repo without a fleet there is nothing to update.
//
// An update that failed hides none of it: the error comes with what the record
// holds, and with the files that wait as far as the update got.
func pending(root string) (unread update.Report, waiting []update.Entry, err error) {
	report, failed := update.Run(root, version.String(), false)
	rec, _, err := update.Load(root)
	if err != nil {
		if failed != nil {
			err = failed // what kept the record from being this build's
		}
		return update.Report{}, nil, err
	}
	if rec.Unread != nil {
		unread = *rec.Unread
	}
	return unread, report.Waiting(), failed
}

// news is what Armada tells of what this build did to the folder and of what
// waits there for the user. An error comes with the news there is all the same.
func news(root string) (string, error) {
	report, waiting, err := pending(root)
	report.Entries = append(report.Entries, waiting...)
	return report.Line(), err
}
