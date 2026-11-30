package httpapi

import (
	"rea-anything/server/internal/endpoint"
	"rea-anything/server/internal/store"
)

func EndpointsOf(findings []store.Finding) []endpoint.Endpoint {
	sources := make([]endpoint.Source, 0, len(findings))
	for _, finding := range findings {
		texts := []string{finding.Label, finding.Summary}
		for _, evidence := range finding.Evidence {
			texts = append(texts, evidence.Source, evidence.Detail)
		}
		sources = append(sources, endpoint.Source{Finding: finding.Seq, Confidence: finding.Confidence, Texts: texts})
	}
	return endpoint.Collect(sources)
}
