package cli

import (
	"encoding/json"

	"github.com/systeampl/syschecks-go/models"
)

var contactMethodCols = []string{"id", "kind", "label", "value", "enabled", "verified"}

var contactMethodFields = []Field{
	{Name: "kind", JSONKey: "kind", Kind: "string", Required: true, Help: "contact method kind (e.g. email, sms, push)"},
	{Name: "label", JSONKey: "label", Kind: "string", Required: false, Help: "label"},
	{Name: "value", JSONKey: "value", Kind: "string", Required: false, Help: "value (e.g. the email address or phone number)"},
}

// contactMethodUpdateFields matches models.ContactMethodUpdate (enabled/label)
// so update exposes --enabled and does not silently accept/drop --kind/--value.
var contactMethodUpdateFields = []Field{
	{Name: "enabled", JSONKey: "enabled", Kind: "bool", Required: false, Help: "enable or disable this contact method"},
	{Name: "label", JSONKey: "label", Kind: "string", Required: false, Help: "label"},
}

// integrationKeyCols is used for `integration-key create`, which returns the
// newly minted key once. integrationKeyListCols is used for `list`, where the
// API omits the secret key and returns status/policy metadata instead.
var (
	integrationKeyCols     = []string{"id", "name", "key", "created_at"}
	integrationKeyListCols = []string{"id", "name", "is_active", "escalation_policy_name", "grouping_type", "created_at"}
)

var integrationKeyFields = []Field{
	{Name: "alert-timeout-seconds", JSONKey: "alert_timeout_seconds", Kind: "int", Required: false, Help: "alert timeout seconds before auto-expiring unrenewed alerts"},
	{Name: "escalation-policy-id", JSONKey: "escalation_policy_id", Kind: "int", Required: true, Help: "escalation policy id"},
	{Name: "grouping-type", JSONKey: "grouping_type", Kind: "string", Required: false, Help: "grouping type"},
	{Name: "grouping-window-seconds", JSONKey: "grouping_window_seconds", Kind: "int", Required: false, Help: "grouping window seconds"},
	{Name: "name", JSONKey: "name", Kind: "string", Required: true, Help: "name"},
}

var integrationKeyUpdateFields = []Field{
	{Name: "alert-timeout-seconds", JSONKey: "alert_timeout_seconds", Kind: "int", Required: false, Help: "alert timeout seconds before auto-expiring unrenewed alerts"},
}

func init() {
	register(&Resource{
		Name: "contact-method", Cols: contactMethodCols, Org: OrgNone, Fields: contactMethodFields, UpdateFields: contactMethodUpdateFields,
		listFn: func(env *cmdCtx, _ *int) ([]map[string]any, error) {
			methods, err := env.SDK.ContactMethods.ListContactMethods(env.Ctx)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(*methods))
			for _, m := range *methods {
				row, err := toMap(m)
				if err != nil {
					return nil, err
				}
				items = append(items, row)
			}
			return items, nil
		},
		// getFn is deliberately nil: there is no GetContactMethod endpoint in
		// the SDK, so newResourceCmd omits `contact-method get`.
		createFn: func(env *cmdCtx, _ *int, body map[string]any) (map[string]any, error) {
			b, err := mapToBody[models.ContactMethodCreate](body)
			if err != nil {
				return nil, err
			}
			m, err := env.SDK.ContactMethods.CreateContactMethod(env.Ctx, b)
			if err != nil {
				return nil, err
			}
			return toMap(m)
		},
		updateFn: func(env *cmdCtx, _ *int, id int, body map[string]any) (map[string]any, error) {
			b, err := mapToBody[models.ContactMethodUpdate](body)
			if err != nil {
				return nil, err
			}
			m, err := env.SDK.ContactMethods.UpdateContactMethod(env.Ctx, id, b)
			if err != nil {
				return nil, err
			}
			return toMap(m)
		},
		deleteFn: func(env *cmdCtx, _ *int, id int) error {
			_, err := env.SDK.ContactMethods.DeleteContactMethod(env.Ctx, id)
			return err
		},
	})

	register(&Resource{
		Name: "integration-key", Cols: integrationKeyCols, ListCols: integrationKeyListCols, Org: OrgArg, Fields: integrationKeyFields, UpdateFields: integrationKeyUpdateFields,
		listFn: func(env *cmdCtx, orgID *int) ([]map[string]any, error) {
			raw, err := env.SDK.IntegrationKeys.ListIntegrationKeys(env.Ctx, *orgID)
			if err != nil {
				return nil, err
			}
			return extractItems(raw, "integration_keys")
		},
		// getFn is deliberately nil: the API exposes no single-key GET endpoint.
		createFn: func(env *cmdCtx, orgID *int, body map[string]any) (map[string]any, error) {
			b, err := mapToBody[models.IntegrationKeyCreate](body)
			if err != nil {
				return nil, err
			}
			raw, err := env.SDK.IntegrationKeys.CreateIntegrationKey(env.Ctx, *orgID, b)
			if err != nil {
				return nil, err
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, err
			}
			return m, nil
		},
		updateFn: func(env *cmdCtx, orgID *int, id int, body map[string]any) (map[string]any, error) {
			b, err := mapToBody[models.IntegrationKeyUpdate](body)
			if err != nil {
				return nil, err
			}
			raw, err := env.SDK.IntegrationKeys.UpdateIntegrationKey(env.Ctx, *orgID, id, b)
			if err != nil {
				return nil, err
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, err
			}
			return m, nil
		},
		// deleteFn maps to RevokeIntegrationKey: there is no separate delete
		// endpoint for integration keys, only revoke.
		deleteFn: func(env *cmdCtx, orgID *int, id int) error {
			_, err := env.SDK.IntegrationKeys.RevokeIntegrationKey(env.Ctx, *orgID, id)
			return err
		},
	})
}
