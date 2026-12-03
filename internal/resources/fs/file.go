// Copyright https://github.com/Foxboron/terraform-provider-openwrt/graphs/contributors 2025, 2026
// SPDX-License-Identifier: MPL-2.0

package fs

import (
	"context"
	"fmt"
	"path"

	rpc "github.com/foxboron/terraform-provider-openwrt/internal/api/luci"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	FsTimeoutSchemaAttribute = schema.SingleNestedAttribute{
		MarkdownDescription: `Filesystem operations timeout configuration`,
		Description:         `Filesystem operations timeout configuration`,
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"write_file": schema.StringAttribute{
				MarkdownDescription: `Write file RPC timeout value`,
				Description:         `Write file RPC timeout value`,
				Optional:            true,
			},
			"read_file": schema.StringAttribute{
				MarkdownDescription: `Read file RPC timeout value`,
				Description:         `Read file RPC timeout value`,
				Optional:            true,
			},
			"remove_file": schema.StringAttribute{
				MarkdownDescription: `Remove file RPC timeout value`,
				Description:         `Remove file RPC timeout value`,
				Optional:            true,
			},
		},
	}
)

type FsTimeoutsModel struct {
	WriteFileTimeout  types.String `tfsdk:"write_file"`
	ReadFileTimeout   types.String `tfsdk:"read_file"`
	RemoveFileTimeout types.String `tfsdk:"remove_file"`
}

type fileModel struct {
	Path    types.String `tfsdk:"path"`
	Name    types.String `tfsdk:"name"`
	Content types.String `tfsdk:"content"`
}

type fileResource struct {
	fsFacade rpc.FsFacade
}

func NewFileResource() resource.Resource {
	return &fileResource{}
}

func (c fileResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = fmt.Sprintf("%s_file", req.ProviderTypeName)
}

func (c fileResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Write configuration files to an arbitray path on the OpenWRT router.",
		Description:         "Write configuration files to an arbitray path on the OpenWRT router.",
		Attributes: map[string]schema.Attribute{
			"path": schema.StringAttribute{
				MarkdownDescription: "Path where file has to be.",
				Description:         "Path where file has to be.",
				Required:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the file.",
				Description:         "Name of the file.",
				Required:            true,
			},
			"content": schema.StringAttribute{
				MarkdownDescription: "The content of the file.",
				Description:         "The content of the file.",
				Required:            true,
			},
		},
	}
}

func (c *fileResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	data := req.ProviderData
	if data == nil {
		return
	}
	fsFacade, ok := data.(rpc.FsFacade)
	if !ok {
		resp.Diagnostics.AddError("Failed to get fs facade", "")
		return
	}
	c.fsFacade = fsFacade
}

func (c fileResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan fileModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	path := path.Join(plan.Path.ValueString(), plan.Name.ValueString())

	if err := c.fsFacade.Writefile(ctx, path, []byte(plan.Content.ValueString())); err != nil {
		resp.Diagnostics.AddError("Failed to write file", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (c fileResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state fileModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	path := path.Join(state.Path.ValueString(), state.Name.ValueString())
	b, err := c.fsFacade.ReadFile(ctx, path)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Failed to read config %q", state.Name.ValueString()), err.Error())
		return
	}

	// Read stores the remote content as is, so out-of-band changes show up as an in-place
	// update with a diff instead of a silent re-create.
	state.Content = types.StringValue(string(b))
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (c fileResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan fileModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	path := path.Join(plan.Path.ValueString(), plan.Name.ValueString())
	if err := c.fsFacade.Writefile(ctx, path, []byte(plan.Content.ValueString())); err != nil {
		resp.Diagnostics.AddError("Failed to write file", err.Error())
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (c fileResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state fileModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	path := path.Join(state.Path.ValueString(), state.Name.ValueString())
	err := c.fsFacade.RemoveFile(ctx, path)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("Failed to delete config file %q", state.Name.ValueString()), err.Error())
		return
	}
}
