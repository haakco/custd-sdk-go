package custd

import (
	"context"
	"time"
)

var (
	alertsTimeStart = time.Date(2026, 11, 20, 6, 0, 0, 0, time.UTC)
	alertsTimeEnd   = time.Date(2026, 11, 21, 6, 0, 0, 0, time.UTC)
	alertsThreshold = 0.05
	alertsEnabled   = true
	alertsRuleReq   = CreateAlertRuleRequest{
		Name:          "High error rate",
		SourceType:    AlertSourceTypeMetric,
		ConditionType: AlertConditionTypeThreshold,
		Severity:      AlertSeverityCritical,
		QueryConfig: AlertQueryConfig{
			Metric:      "http.server.errors",
			Aggregate:   AlertMetricAggregateRate,
			ServiceName: "api",
		},
		ConditionConfig: AlertConditionConfig{
			Operator:  AlertConditionOperatorGt,
			Threshold: &alertsThreshold,
		},
		EvalIntervalSeconds: 60,
		WindowSeconds:       300,
	}
	alertsQuietTimeReq = CreateAlertQuietTimeRequest{
		Name:        "Overnight maintenance",
		Timezone:    "Africa/Johannesburg",
		DaysOfWeek:  []int64{0, 6},
		StartMinute: 0,
		EndMinute:   360,
	}
)

// alertsSurfaceRows are the metric and log alerting operations.
var alertsSurfaceRows = []surfaceRow{
	{
		id:   "alerts-api GET /api/v1/alerts/active",
		path: "/api/v1/alerts/active",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.ListActiveAlerts(context.Background(), "rule-1", ActiveAlertStateFiring)
			return err
		},
	},
	{
		id:   "alerts-api GET /api/v1/alerts/history",
		path: "/api/v1/alerts/history",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.ListAlertHistory(context.Background(), "rule-1", AlertStateFiring, true, alertsTimeStart, alertsTimeEnd, 50, 10)
			return err
		},
	},
	{
		id:   "alerts-api GET /api/v1/alerts/quiet-times",
		path: "/api/v1/alerts/quiet-times",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.ListAlertQuietTimes(context.Background())
			return err
		},
	},
	{
		id:   "alerts-api POST /api/v1/alerts/quiet-times",
		path: "/api/v1/alerts/quiet-times",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.CreateAlertQuietTime(context.Background(), alertsQuietTimeReq)
			return err
		},
	},
	{
		id:   "alerts-api GET /api/v1/alerts/quiet-times/{uuid}",
		path: "/api/v1/alerts/quiet-times/qt-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.GetAlertQuietTime(context.Background(), "qt-1")
			return err
		},
	},
	{
		id:   "alerts-api PATCH /api/v1/alerts/quiet-times/{uuid}",
		path: "/api/v1/alerts/quiet-times/qt-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.UpdateAlertQuietTime(context.Background(), "qt-1", UpdateAlertQuietTimeRequest{
				Name:    "Updated quiet time",
				Enabled: &alertsEnabled,
			})
			return err
		},
	},
	{
		id:   "alerts-api DELETE /api/v1/alerts/quiet-times/{uuid}",
		path: "/api/v1/alerts/quiet-times/qt-1",
		call: func(e *surfaceEnv) error {
			return e.client.Alerts.DeleteAlertQuietTime(context.Background(), "qt-1")
		},
	},
	{
		id:   "alerts-api GET /api/v1/alerts/rules",
		path: "/api/v1/alerts/rules",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.ListAlertRules(context.Background())
			return err
		},
	},
	{
		id:   "alerts-api POST /api/v1/alerts/rules",
		path: "/api/v1/alerts/rules",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.CreateAlertRule(context.Background(), alertsRuleReq)
			return err
		},
	},
	{
		id:   "alerts-api POST /api/v1/alerts/rules/evaluate",
		path: "/api/v1/alerts/rules/evaluate",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.EvaluateAlertRule(context.Background(), alertsRuleReq)
			return err
		},
	},
	{
		id:   "alerts-api GET /api/v1/alerts/rules/{uuid}",
		path: "/api/v1/alerts/rules/rule-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.GetAlertRule(context.Background(), "rule-1")
			return err
		},
	},
	{
		id:   "alerts-api PATCH /api/v1/alerts/rules/{uuid}",
		path: "/api/v1/alerts/rules/rule-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.UpdateAlertRule(context.Background(), "rule-1", UpdateAlertRuleRequest{
				Name:    "Updated rule",
				Enabled: &alertsEnabled,
			})
			return err
		},
	},
	{
		id:   "alerts-api DELETE /api/v1/alerts/rules/{uuid}",
		path: "/api/v1/alerts/rules/rule-1",
		call: func(e *surfaceEnv) error {
			return e.client.Alerts.DeleteAlertRule(context.Background(), "rule-1")
		},
	},
	{
		id:   "alerts-api POST /api/v1/alerts/rules/{uuid}/test",
		path: "/api/v1/alerts/rules/rule-1/test",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.TestAlertRule(context.Background(), "rule-1")
			return err
		},
	},
	{
		id:   "alerts-api GET /api/v1/alerts/silences",
		path: "/api/v1/alerts/silences",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.ListAlertSilences(context.Background(), true)
			return err
		},
	},
	{
		id:   "alerts-api POST /api/v1/alerts/silences",
		path: "/api/v1/alerts/silences",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.CreateAlertSilence(context.Background(), CreateAlertSilenceRequest{
				StartsAt: alertsTimeStart,
				EndsAt:   alertsTimeEnd,
				Reason:   "Planned maintenance",
				RuleUUID: "rule-1",
			})
			return err
		},
	},
	{
		id:   "alerts-api GET /api/v1/alerts/silences/{uuid}",
		path: "/api/v1/alerts/silences/sil-1",
		call: func(e *surfaceEnv) error {
			_, err := e.client.Alerts.GetAlertSilence(context.Background(), "sil-1")
			return err
		},
	},
	{
		id:   "alerts-api DELETE /api/v1/alerts/silences/{uuid}",
		path: "/api/v1/alerts/silences/sil-1",
		call: func(e *surfaceEnv) error {
			return e.client.Alerts.RevokeAlertSilence(context.Background(), "sil-1")
		},
	},
}
