package interfaces

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"bosapi/backend/internal/platform/httpapi"
	"github.com/gin-gonic/gin"
)

func TestPeriodicQuotaResetScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name, role, path, body, wantPeriod string
		org, key, scope                    uint64
		status                             int
	}{
		{"platform single default all", "super_admin", "/admin/keys/7/reset-periodic-quota", "", "all", 0, 7, 0, 200},
		{"organization single daily", "org_admin", "/admin/keys/7/reset-periodic-quota", `{"period":"daily"}`, "daily", 3, 7, 3, 200},
		{"platform all organization keys weekly", "super_admin", "/admin/organizations/3/keys/reset-periodic-quota", `{"period":"weekly"}`, "weekly", 0, 0, 3, 200},
		{"organization all own keys monthly", "org_admin", "/admin/organizations/3/keys/reset-periodic-quota", `{"period":"monthly"}`, "monthly", 3, 0, 3, 200},
		{"invalid period rejected", "super_admin", "/admin/keys/7/reset-periodic-quota", `{"period":"yearly"}`, "", 0, 0, 0, 400},
		{"cross organization rejected", "org_admin", "/admin/organizations/4/keys/reset-periodic-quota", "", "", 3, 0, 0, 403},
		{"missing organization rejected", "org_admin", "/admin/keys/7/reset-periodic-quota", "", "", 0, 0, 0, 403},
		{"non administrator rejected", "user", "/admin/keys/7/reset-periodic-quota", "", "", 3, 0, 0, 403},
		{"zero key rejected", "super_admin", "/admin/keys/0/reset-periodic-quota", "", "", 0, 0, 0, 400},
		{"zero organization rejected", "super_admin", "/admin/organizations/0/keys/reset-periodic-quota", "", "", 0, 0, 0, 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &adminKeyServiceStub{}
			router := gin.New()
			router.Use(func(ctx *gin.Context) {
				ctx.Set("identity", httpapi.Claims{Role: tt.role, OrganizationID: tt.org, UserID: 1})
			})
			NewAdminKeyHandler(stub).RegisterRoutes(router.Group("/admin"))
			var req *http.Request
			if tt.body != "" {
				req = httptest.NewRequest(http.MethodPost, tt.path, bytes.NewBufferString(tt.body))
				req.Header.Set("Content-Type", "application/json")
			} else {
				req = httptest.NewRequest(http.MethodPost, tt.path, nil)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != tt.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			calls := 0
			if tt.status == 200 {
				calls = 1
			}
			if stub.periodicCalls != calls || stub.periodicKey != tt.key || stub.periodicOrg != tt.scope || stub.periodicPeriod != tt.wantPeriod {
				t.Fatalf("calls=%d key=%d organization=%d period=%q", stub.periodicCalls, stub.periodicKey, stub.periodicOrg, stub.periodicPeriod)
			}
		})
	}
}

func TestUpdateKeyExplicitCalendarCycles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, useCalendar := range []bool{false, true} {
		t.Run(fmt.Sprint(useCalendar), func(t *testing.T) {
			stub := &adminKeyServiceStub{}
			router := gin.New()
			router.Use(func(ctx *gin.Context) {
				ctx.Set("identity", httpapi.Claims{Role: "org_admin", OrganizationID: 3, UserID: 1})
			})
			NewAdminKeyHandler(stub).RegisterRoutes(router.Group("/admin"))
			body := fmt.Sprintf(`{"name":"renamed","quota_reset_start_at":null,"use_calendar_quota_cycles":%t}`, useCalendar)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/admin/keys/7", bytes.NewBufferString(body)))
			if response.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if stub.updatedOrg != 3 {
				t.Fatalf("organization scope=%d", stub.updatedOrg)
			}
			flag, supplied := stub.updated["use_calendar_quota_cycles"]
			if supplied != useCalendar || useCalendar && flag != true {
				t.Fatalf("updates=%v", stub.updated)
			}
		})
	}
}
