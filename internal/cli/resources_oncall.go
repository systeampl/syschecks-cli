package cli

import (
	"github.com/systeampl/syschecks-go/models"
)

var oncallScheduleCols = []string{"id", "name", "rotation_type", "timezone", "is_active"}

var oncallScheduleFields = []Field{
	{Name: "name", JSONKey: "name", Kind: "string", Required: true, Help: "name"},
	{Name: "rotation-end", JSONKey: "rotation_end", Kind: "string", Required: false, Help: "rotation end timestamp (RFC3339)"},
	{Name: "rotation-length", JSONKey: "rotation_length", Kind: "int", Required: false, Help: "rotation handoff length"},
	{Name: "rotation-start", JSONKey: "rotation_start", Kind: "string", Required: false, Help: "rotation start timestamp (RFC3339)"},
	{Name: "rotation-type", JSONKey: "rotation_type", Kind: "string", Required: false, Help: "rotation type"},
	{Name: "rotation-unit", JSONKey: "rotation_unit", Kind: "string", Required: false, Help: "rotation handoff unit (hour, day, week)"},
	{Name: "timezone", JSONKey: "timezone", Kind: "string", Required: false, Help: "timezone"},
}

var oncallScheduleUpdateFields = []Field{
	{Name: "is-active", JSONKey: "is_active", Kind: "bool", Required: false, Help: "is active"},
	{Name: "name", JSONKey: "name", Kind: "string", Required: false, Help: "name"},
	{Name: "rotation-end", JSONKey: "rotation_end", Kind: "string", Required: false, Help: "rotation end timestamp (RFC3339)"},
	{Name: "rotation-length", JSONKey: "rotation_length", Kind: "int", Required: false, Help: "rotation handoff length"},
	{Name: "rotation-start", JSONKey: "rotation_start", Kind: "string", Required: false, Help: "rotation start timestamp (RFC3339)"},
	{Name: "rotation-type", JSONKey: "rotation_type", Kind: "string", Required: false, Help: "rotation type"},
	{Name: "rotation-unit", JSONKey: "rotation_unit", Kind: "string", Required: false, Help: "rotation handoff unit (hour, day, week)"},
	{Name: "timezone", JSONKey: "timezone", Kind: "string", Required: false, Help: "timezone"},
}

var escalationPolicyCols = []string{"id", "name", "is_active", "team_id", "team_name"}

var escalationPolicyFields = []Field{
	{Name: "name", JSONKey: "name", Kind: "string", Required: true, Help: "name"},
	{Name: "reminder-interval-minutes", JSONKey: "reminder_interval_minutes", Kind: "int", Required: false, Help: "repeat reminder interval in minutes"},
}

var escalationPolicyUpdateFields = []Field{
	{Name: "is-active", JSONKey: "is_active", Kind: "bool", Required: false, Help: "is active"},
	{Name: "name", JSONKey: "name", Kind: "string", Required: false, Help: "name"},
	{Name: "reminder-interval-minutes", JSONKey: "reminder_interval_minutes", Kind: "int", Required: false, Help: "repeat reminder interval in minutes"},
}

func init() {
	register(&Resource{
		Name: "oncall-schedule", Cols: oncallScheduleCols, Org: OrgArg, Fields: oncallScheduleFields, UpdateFields: oncallScheduleUpdateFields,
		listFn: func(env *cmdCtx, orgID *int) ([]map[string]any, error) {
			schedules, err := env.SDK.Oncall.ListSchedules(env.Ctx, *orgID, nil)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(*schedules))
			for _, s := range *schedules {
				m, err := toMap(s)
				if err != nil {
					return nil, err
				}
				items = append(items, m)
			}
			return items, nil
		},
		getFn: func(env *cmdCtx, orgID *int, id int) (map[string]any, error) {
			s, err := env.SDK.Oncall.GetSchedule(env.Ctx, *orgID, id)
			if err != nil {
				return nil, err
			}
			return toMap(s)
		},
		createFn: func(env *cmdCtx, orgID *int, body map[string]any) (map[string]any, error) {
			b, err := mapToBody[models.ScheduleCreate](body)
			if err != nil {
				return nil, err
			}
			s, err := env.SDK.Oncall.CreateSchedule(env.Ctx, *orgID, b)
			if err != nil {
				return nil, err
			}
			return toMap(s)
		},
		updateFn: func(env *cmdCtx, orgID *int, id int, body map[string]any) (map[string]any, error) {
			b, err := mapToBody[models.ScheduleUpdate](body)
			if err != nil {
				return nil, err
			}
			s, err := env.SDK.Oncall.UpdateSchedule(env.Ctx, *orgID, id, b)
			if err != nil {
				return nil, err
			}
			return toMap(s)
		},
		deleteFn: func(env *cmdCtx, orgID *int, id int) error {
			_, err := env.SDK.Oncall.DeleteSchedule(env.Ctx, *orgID, id)
			return err
		},
	})

	register(&Resource{
		Name: "escalation-policy", Cols: escalationPolicyCols, Org: OrgArg, Fields: escalationPolicyFields, UpdateFields: escalationPolicyUpdateFields,
		listFn: func(env *cmdCtx, orgID *int) ([]map[string]any, error) {
			policies, err := env.SDK.Oncall.ListPolicies(env.Ctx, *orgID, nil)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(*policies))
			for _, p := range *policies {
				m, err := toMap(p)
				if err != nil {
					return nil, err
				}
				items = append(items, m)
			}
			return items, nil
		},
		getFn: func(env *cmdCtx, orgID *int, id int) (map[string]any, error) {
			p, err := env.SDK.Oncall.GetPolicy(env.Ctx, *orgID, id)
			if err != nil {
				return nil, err
			}
			return toMap(p)
		},
		createFn: func(env *cmdCtx, orgID *int, body map[string]any) (map[string]any, error) {
			b, err := mapToBody[models.EscalationPolicyCreate](body)
			if err != nil {
				return nil, err
			}
			p, err := env.SDK.Oncall.CreatePolicy(env.Ctx, *orgID, b)
			if err != nil {
				return nil, err
			}
			return toMap(p)
		},
		updateFn: func(env *cmdCtx, orgID *int, id int, body map[string]any) (map[string]any, error) {
			b, err := mapToBody[models.EscalationPolicyUpdate](body)
			if err != nil {
				return nil, err
			}
			p, err := env.SDK.Oncall.UpdatePolicy(env.Ctx, *orgID, id, b)
			if err != nil {
				return nil, err
			}
			return toMap(p)
		},
		deleteFn: func(env *cmdCtx, orgID *int, id int) error {
			_, err := env.SDK.Oncall.DeletePolicy(env.Ctx, *orgID, id)
			return err
		},
	})
}
