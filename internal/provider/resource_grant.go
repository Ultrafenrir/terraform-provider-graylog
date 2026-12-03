package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/Ultrafenrir/terraform-provider-graylog/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type grantResource struct{ client *client.Client }

type grantModel struct {
	ID          types.String `tfsdk:"id"`
	EntityType  types.String `tfsdk:"entity_type"`
	EntityID    types.String `tfsdk:"entity_id"`
	GranteeType types.String `tfsdk:"grantee_type"`
	GranteeID   types.String `tfsdk:"grantee_id"`
	Capability  types.String `tfsdk:"capability"`
	EntityGRN   types.String `tfsdk:"entity_grn"`
	GranteeGRN  types.String `tfsdk:"grantee_grn"`
	GrantID     types.String `tfsdk:"grant_id"`
}

// Graylog updates all shares of an entity in one request. Terraform can
// create multiple graylog_grant resources concurrently, so serialize the
// read-modify-write sequence per entity to prevent those resources from
// overwriting each other.
var grantEntityLocks sync.Map

func lockGrantEntity(entityGRN string) func() {
	value, _ := grantEntityLocks.LoadOrStore(entityGRN, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func NewGrantResource() resource.Resource { return &grantResource{} }

func (r *grantResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "graylog_grant"
}

func (r *grantResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "Shares one Graylog entity with a user or team through the Authorization Grants API. Roles authorize actions globally; grants provide access to the specific entity.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Synthetic identifier '<entity_grn>|<grantee_grn>'.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"entity_type": schema.StringAttribute{
				Required:      true,
				Description:   "Entity GRN type, for example stream, dashboard, search, event_definition, notification, output, or search_filter.",
				PlanModifiers: replace,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z][a-z0-9_-]*$`), "must be a GRN type such as stream or dashboard"),
				},
			},
			"entity_id": schema.StringAttribute{
				Required:      true,
				Description:   "Graylog ID of the entity to share.",
				PlanModifiers: replace,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"grantee_type": schema.StringAttribute{
				Required:      true,
				Description:   "Recipient GRN type: user, team, or builtin-team. Teams require Graylog Enterprise; builtin-team with grantee_id 'everyone' works in Graylog Open.",
				PlanModifiers: replace,
				Validators:    []validator.String{stringvalidator.OneOf("user", "team", "builtin-team")},
			},
			"grantee_id": schema.StringAttribute{
				Required:      true,
				Description:   "Recipient identifier. For user, either a username or Graylog object ID; for builtin-team use 'everyone'.",
				PlanModifiers: replace,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"capability": schema.StringAttribute{
				Required:    true,
				Description: "Sharing level: view (use), manage (edit/operate), or own (manage, reshare, and delete where supported).",
				Validators:  []validator.String{stringvalidator.OneOf("view", "manage", "own")},
			},
			"entity_grn": schema.StringAttribute{
				Computed:      true,
				Description:   "Resolved entity GRN sent to Graylog.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"grantee_grn": schema.StringAttribute{
				Computed:      true,
				Description:   "Resolved recipient GRN sent to Graylog.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"grant_id": schema.StringAttribute{
				Computed:    true,
				Description: "GRN of the server-side Graylog grant.",
			},
		},
	}
}

func (r *grantResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*client.Client)
	}
}

func (r *grantResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data grantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.resolveIdentity(ctx, &data); err != nil {
		resp.Diagnostics.AddError("Error resolving Graylog grant", err.Error())
		return
	}
	share, err := r.apply(ctx, data.EntityGRN.ValueString(), data.GranteeGRN.ValueString(), data.Capability.ValueString(), false)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Graylog grant", err.Error())
		return
	}
	setGrantState(&data, share)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *grantResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data grantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	shares, err := r.client.WithContext(ctx).PrepareEntityShares(data.EntityGRN.ValueString())
	if err != nil {
		if errors.Is(err, client.ErrNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading Graylog grant", err.Error())
		return
	}
	share, ok := findActiveShare(shares.ActiveShares, data.GranteeGRN.ValueString())
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}
	setGrantState(&data, share)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *grantResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data grantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.resolveIdentity(ctx, &data); err != nil {
		resp.Diagnostics.AddError("Error resolving Graylog grant", err.Error())
		return
	}
	share, err := r.apply(ctx, data.EntityGRN.ValueString(), data.GranteeGRN.ValueString(), data.Capability.ValueString(), false)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Graylog grant", err.Error())
		return
	}
	setGrantState(&data, share)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *grantResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data grantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.apply(ctx, data.EntityGRN.ValueString(), data.GranteeGRN.ValueString(), "", true)
	if err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Error deleting Graylog grant", err.Error())
	}
}

func (r *grantResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	entityGRN, granteeGRN, ok := strings.Cut(strings.TrimSpace(req.ID), "|")
	entityType, entityID, entityOK := splitGRN(entityGRN)
	granteeType, granteeID, granteeOK := splitGRN(granteeGRN)
	if !ok || !entityOK || !granteeOK {
		resp.Diagnostics.AddError("Invalid import ID", "Expected '<entity_grn>|<grantee_grn>', for example 'grn::::stream:abc|grn::::user:0123456789abcdef01234567'.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), grantSyntheticID(entityGRN, granteeGRN))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("entity_type"), entityType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("entity_id"), entityID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("grantee_type"), granteeType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("grantee_id"), granteeID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("entity_grn"), entityGRN)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("grantee_grn"), granteeGRN)...)
}

func (r *grantResource) resolveIdentity(ctx context.Context, data *grantModel) error {
	entityGRN := makeGRN(data.EntityType.ValueString(), data.EntityID.ValueString())
	granteeType, granteeID := data.GranteeType.ValueString(), data.GranteeID.ValueString()
	if granteeType == "user" {
		if strings.HasPrefix(granteeID, "grn::::user:") {
			_, granteeID, _ = splitGRN(granteeID)
		} else if !isObjectID(granteeID) {
			users, err := r.client.WithContext(ctx).ListUsers()
			if err != nil {
				return fmt.Errorf("resolve user %q: %w", granteeID, err)
			}
			found := false
			for _, user := range users {
				if user.Username == granteeID || user.ID == granteeID {
					if user.ID == "" {
						return fmt.Errorf("Graylog did not return an object ID for user %q", granteeID)
					}
					granteeID, found = user.ID, true
					break
				}
			}
			if !found {
				return fmt.Errorf("Graylog user %q was not found", data.GranteeID.ValueString())
			}
		}
	}
	granteeGRN := makeGRN(granteeType, granteeID)
	data.EntityGRN = types.StringValue(entityGRN)
	data.GranteeGRN = types.StringValue(granteeGRN)
	data.ID = types.StringValue(grantSyntheticID(entityGRN, granteeGRN))
	return nil
}

func (r *grantResource) apply(ctx context.Context, entityGRN, granteeGRN, capability string, remove bool) (client.ActiveShare, error) {
	unlock := lockGrantEntity(entityGRN)
	defer unlock()

	current, err := r.client.WithContext(ctx).PrepareEntityShares(entityGRN)
	if err != nil {
		return client.ActiveShare{}, err
	}
	capabilities := make(map[string]string, len(current.ActiveShares)+1)
	for _, share := range current.ActiveShares {
		capabilities[share.Grantee] = share.Capability
	}
	if remove {
		if _, exists := capabilities[granteeGRN]; !exists {
			return client.ActiveShare{}, nil
		}
		delete(capabilities, granteeGRN)
	} else {
		capabilities[granteeGRN] = capability
	}
	updated, err := r.client.WithContext(ctx).UpdateEntityShares(entityGRN, capabilities)
	if err != nil {
		return client.ActiveShare{}, err
	}
	if remove {
		return client.ActiveShare{}, nil
	}
	if share, ok := findActiveShare(updated.ActiveShares, granteeGRN); ok {
		return share, nil
	}
	// Some Graylog releases return no body after a successful update.
	refreshed, err := r.client.WithContext(ctx).PrepareEntityShares(entityGRN)
	if err != nil {
		return client.ActiveShare{}, err
	}
	if share, ok := findActiveShare(refreshed.ActiveShares, granteeGRN); ok {
		return share, nil
	}
	return client.ActiveShare{}, fmt.Errorf("Graylog accepted the sharing update but did not return the grant for %s", granteeGRN)
}

func setGrantState(data *grantModel, share client.ActiveShare) {
	data.ID = types.StringValue(grantSyntheticID(data.EntityGRN.ValueString(), data.GranteeGRN.ValueString()))
	data.Capability = types.StringValue(share.Capability)
	data.GrantID = types.StringValue(share.Grant)
}

func findActiveShare(shares []client.ActiveShare, granteeGRN string) (client.ActiveShare, bool) {
	for _, share := range shares {
		if share.Grantee == granteeGRN {
			return share, true
		}
	}
	return client.ActiveShare{}, false
}

func makeGRN(kind, id string) string { return "grn::::" + kind + ":" + id }

func splitGRN(grn string) (string, string, bool) {
	const prefix = "grn::::"
	if !strings.HasPrefix(grn, prefix) {
		return "", "", false
	}
	kind, id, ok := strings.Cut(strings.TrimPrefix(grn, prefix), ":")
	return kind, id, ok && kind != "" && id != ""
}

func grantSyntheticID(entityGRN, granteeGRN string) string { return entityGRN + "|" + granteeGRN }

var objectIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{24}$`)

func isObjectID(value string) bool { return objectIDPattern.MatchString(value) }
