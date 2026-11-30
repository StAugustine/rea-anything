package httpapi

import (
	"net/http"

	"rea-anything/server/internal/store"
)

func ownedBy(r *http.Request, job store.Job) bool {
	owner, known := knownOwner(r)
	return known && owner == job.Owner
}

func shownFindings(job store.Job, mine bool, findings []store.Finding) []store.Finding {
	if mine || job.Evidence == store.EvidenceFull {
		return findings
	}
	shown := make([]store.Finding, len(findings))
	for i, finding := range findings {
		evidence := make([]store.Evidence, len(finding.Evidence))
		for j, item := range finding.Evidence {
			evidence[j] = store.Evidence{Source: item.Source, Origin: item.Origin}
		}
		finding.Evidence = evidence
		shown[i] = finding
	}
	return shown
}

func shownReport(job store.Job, mine bool) string {
	if mine || job.Evidence == store.EvidenceFull {
		return job.Report
	}
	return ""
}
