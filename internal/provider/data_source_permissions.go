package provider

import (
	"context"

	"github.com/Ultrafenrir/terraform-provider-graylog/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type permissionsDataSource struct{ client *client.Client }

type permissionNamespaceModel struct {
	Namespace types.String `tfsdk:"namespace"`
	Actions   types.Set    `tfsdk:"actions"`
}

type permissionsDataSourceModel struct {
	Namespaces  []permissionNamespaceModel `tfsdk:"namespaces"`
	Permissions types.Set                  `tfsdk:"permissions"`
}

func NewPermissionsDataSource() datasource.DataSource { return &permissionsDataSource{} }

func (d *permissionsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "graylog_permissions"
}

func (d *permissionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the permission namespaces and actions published by the connected Graylog instance. This includes permissions contributed by installed plugins.",
		Attributes: map[string]schema.Attribute{
			"namespaces": schema.ListNestedAttribute{
				Computed:    true,
				Description: "Permission namespaces in deterministic alphabetical order.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"namespace": schema.StringAttribute{Computed: true, Description: "Permission namespace."},
					"actions":   schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Actions published for this namespace."},
				}},
			},
			"permissions": schema.SetAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Flattened set of every published namespace:action permission string.",
			},
		},
	}
}

func (d *permissionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*client.Client)
}

func (d *permissionsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	catalog, err := d.client.WithContext(ctx).ListPermissions()
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Graylog permissions", err.Error())
		return
	}

	data := permissionsDataSourceModel{
		Namespaces: make([]permissionNamespaceModel, 0, len(catalog)),
	}
	flattened := make([]string, 0)
	for _, namespace := range catalog {
		actions, diags := types.SetValueFrom(ctx, types.StringType, namespace.Actions)
		resp.Diagnostics.Append(diags...)
		data.Namespaces = append(data.Namespaces, permissionNamespaceModel{
			Namespace: types.StringValue(namespace.Name),
			Actions:   actions,
		})
		for _, action := range namespace.Actions {
			flattened = append(flattened, namespace.Name+":"+action)
		}
	}
	permissions, diags := types.SetValueFrom(ctx, types.StringType, flattened)
	resp.Diagnostics.Append(diags...)
	data.Permissions = permissions
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
