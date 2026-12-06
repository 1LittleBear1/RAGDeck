package kb

import (
	obs "interview-agents/internal/contexts/governance/application/observability"
	access "interview-agents/internal/contexts/kb/application/access"
	online "interview-agents/internal/contexts/retrieval/application/online"
)

type releaseSummaryResponse = obs.ReleaseSummaryResponse

var percentileInt64 = obs.PercentileInt64
var resolveMetricsOverviewRange = obs.ResolveMetricsOverviewRange
var alignTimeBucket = obs.AlignTimeBucket
var buildIngestSuccessRateSeries = obs.BuildIngestSuccessRateSeries
var buildRetrieveRequestCountSeries = obs.BuildRetrieveRequestCountSeries
var buildRetrieveP95Series = obs.BuildRetrieveP95Series
var buildRetrieveEmptyRateSeries = obs.BuildRetrieveEmptyRateSeries
var buildParentFillAppliedRateSeries = obs.BuildParentFillAppliedRateSeries
var buildEvidenceRefusalRateSeries = obs.BuildEvidenceRefusalRateSeries
var buildRouteSpecificRewriteGainRateSeries = obs.BuildRouteSpecificRewriteGainRateSeries
var buildModelRewriteErrorRateSeries = obs.BuildModelRewriteErrorRateSeries
var buildCitationSupportScoreSeries = obs.BuildCitationSupportScoreSeries
var buildRouteContributionTotal = obs.BuildRouteContributionTotal
var buildRewriteGainBucketCounts = obs.BuildRewriteGainBucketCounts
var buildRetrieveErrorTopN = obs.BuildRetrieveErrorTopN
var buildCostOverviewSeries = obs.BuildCostOverviewSeries
var bucketIndex = obs.BucketIndex

type metricsOverviewResponse = obs.MetricsOverviewResponse

var buildReleaseSummary = obs.BuildReleaseSummary
var firstNonEmptyString = obs.FirstNonEmptyString

type citation = online.Citation
type retrieveItem = online.RetrieveItem

var mustKnowledgeBaseExist = access.MustKnowledgeBaseExist
var persistAuditEvent = obs.RecordAudit
