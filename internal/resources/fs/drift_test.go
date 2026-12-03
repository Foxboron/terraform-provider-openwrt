// Copyright https://github.com/Foxboron/terraform-provider-openwrt/graphs/contributors 2025, 2026
// SPDX-License-Identifier: MPL-2.0

package fs_test

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/foxboron/terraform-provider-openwrt/internal/api/luci"
	"github.com/foxboron/terraform-provider-openwrt/internal/testutil"
	"github.com/foxboron/terraform-provider-openwrt/mocks"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"go.uber.org/mock/gomock"
)

// remoteFiles stands in for the router filesystem: what is written is what is read back.
type remoteFiles struct {
	mu    sync.Mutex
	files map[string][]byte
}

func (r *remoteFiles) Writefile(_ context.Context, path string, data []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[path] = data
	return nil
}

func (r *remoteFiles) ReadFile(_ context.Context, path string) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.files[path], nil
}

func (r *remoteFiles) RemoveFile(_ context.Context, path string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.files, path)
	return nil
}

func (r *remoteFiles) editByHand(path string, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[path] = data
}

const driftProvider = `
provider "openwrt" {
	user = "root"
	password = "test"
	remote = "http://test.lan:8080"
}
`

// TestAccFs_DriftIsAnInPlaceUpdate: a file changed on the router outside terraform shows up
// as an in-place update, and applying it converges to an empty plan.
func TestAccFs_DriftIsAnInPlaceUpdate(t *testing.T) {
	os.Setenv("TF_ACC", "1")    //nolint:errcheck
	defer os.Unsetenv("TF_ACC") //nolint:errcheck

	cases := []struct {
		name       string
		addr       string
		remotePath string
		config     string
	}{
		{
			name:       "configfile",
			addr:       "openwrt_configfile.test",
			remotePath: "/etc/config/system",
			config: driftProvider + `
resource "openwrt_configfile" "test" {
	name    = "system"
	content = "config system\n"
}`,
		},
		{
			name:       "file",
			addr:       "openwrt_file.test",
			remotePath: "/etc/dnsmasq.conf",
			config: driftProvider + `
resource "openwrt_file" "test" {
	path    = "/etc"
	name    = "dnsmasq.conf"
	content = "port=53\n"
}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			rpcFactory := mocks.NewMockRPCFactory(ctrl)
			theRPC := mocks.NewMockRPC(ctrl)
			remote := &remoteFiles{files: map[string][]byte{}}

			rpcFactory.
				EXPECT().
				Get(gomock.Any(), "http://test.lan:8080", "root", "test", gomock.Any()).
				DoAndReturn(func(_ context.Context, _, _, _ string, _ luci.Timeouts) (luci.RPC, error) {
					return theRPC, nil
				}).
				AnyTimes()
			theRPC.EXPECT().Writefile(gomock.Any(), tc.remotePath, gomock.Any()).DoAndReturn(remote.Writefile).AnyTimes()
			theRPC.EXPECT().ReadFile(gomock.Any(), tc.remotePath).DoAndReturn(remote.ReadFile).AnyTimes()
			theRPC.EXPECT().RemoveFile(gomock.Any(), tc.remotePath).DoAndReturn(remote.RemoveFile).Times(1)
			theRPC.EXPECT().CommitOrRevert(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: testutil.TestAccFactories(rpcFactory),
				Steps: []resource.TestStep{
					{
						Config: tc.config,
					},
					{
						PreConfig: func() {
							remote.editByHand(tc.remotePath, []byte("changed by hand\n"))
						},
						Config: tc.config,
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction(tc.addr, plancheck.ResourceActionUpdate),
							},
							PostApplyPostRefresh: []plancheck.PlanCheck{
								plancheck.ExpectEmptyPlan(),
							},
						},
					},
				},
			})
		})
	}
}
