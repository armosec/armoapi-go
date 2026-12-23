package armotypes

import "time"

// Deprecated: WorkloadViews is superseded by the workload inventory (the discovery
// surface, served at /api/v1/inventory). Its row type is backend-only and lives in
// armosec/backend (armosec-infra/apitypes/workloadinventory.Item). Do not add or
// extend fields on WorkloadViews.
type WorkloadViews struct {
	WorkloadName       string     `json:"workloadName"`
	Kind               string     `json:"kind"` // will be deprecated in the future after type is introduced
	Type               string     `json:"type"`
	Cluster            string     `json:"cluster"`
	AccountID          string     `json:"accountId"`
	Region             string     `json:"region"`
	Provider           string     `json:"provider"`
	Namespace          string     `json:"namespace"`
	CreationTimestamp  *time.Time `json:"creationTimestamp,omitempty"`
	CompletionStatus   string     `json:"completionStatus,omitempty"`
	Status             string     `json:"status,omitempty"`
	LearningPeriod     string     `json:"learningPeriod,omitempty"`
	RiskFactors        []string   `json:"riskFactors,omitempty"`
	LearningPercentage *int       `json:"learningPercentage,omitempty"`
	HostName           string     `json:"hostName,omitempty"`
	// Deprecated: the agentic badge belongs on the workload inventory row (the
	// inventory is the discovery surface). Do not add/extend the agentic badge on
	// WorkloadViews.
	IsAgentic bool `json:"isAgentic,omitempty"`
}
