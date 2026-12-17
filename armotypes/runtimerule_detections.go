package armotypes

import kjson "k8s.io/apimachinery/pkg/util/json"

// DetectionType selects whether repeated observations of a member count.
type DetectionType string

const (
	DetectionThreshold DetectionType = "threshold"
	DetectionDistinct  DetectionType = "distinct"
)

// Detection declares a sliding event-time window. Name is local to the rule.
// Scope selects container, pod or node. GroupBy and DistinctBy are literal
// scalar field paths. Only distinct windows require and accept DistinctBy.
// The agent checks Window (a Go duration) and Threshold against its limits.
// Portal metadata stays off the wire for declarations and their conditions.
type Detection struct {
	*PortalBase `json:"-" yaml:"-" bson:"-"`
	Name        string               `json:"name" yaml:"name" bson:"name"`
	Type        DetectionType        `json:"type" yaml:"type" bson:"type"`
	EventType   EventType            `json:"eventType" yaml:"eventType" bson:"eventType"`
	Scope       StateScope           `json:"scope" yaml:"scope" bson:"scope"`
	When        []DetectionCondition `json:"when,omitempty" yaml:"when,omitempty" bson:"when,omitempty"`
	GroupBy     string               `json:"groupBy" yaml:"groupBy" bson:"groupBy"`
	DistinctBy  string               `json:"distinctBy,omitempty" yaml:"distinctBy,omitempty" bson:"distinctBy,omitempty"`
	Threshold   int                  `json:"threshold" yaml:"threshold" bson:"threshold"`
	Window      string               `json:"window" yaml:"window" bson:"window"`
}

// DetectionCondition compares a registered event field with a literal.
// All conditions must match. The in operator takes a list. The ==, != and
// prefix operators take a scalar. Zero and false are meaningful filter values.
type DetectionCondition struct {
	*PortalBase `json:"-" yaml:"-" bson:"-"`
	Field       string `json:"field" yaml:"field" bson:"field"`
	Op          string `json:"op" yaml:"op" bson:"op"`
	Value       any    `json:"value" yaml:"value" bson:"value"`
}

// UnmarshalJSON keeps integer literals as int64, including inside lists.
// The agent rejects floating-point values for integer fields.
func (c *DetectionCondition) UnmarshalJSON(data []byte) error {
	type wire DetectionCondition
	return kjson.Unmarshal(data, (*wire)(c))
}
