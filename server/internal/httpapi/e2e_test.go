package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cat-keeper/server/internal/config"
	"cat-keeper/server/internal/datex"
	"cat-keeper/server/internal/model"
	"cat-keeper/server/internal/repo"
	"cat-keeper/server/internal/service"
	"cat-keeper/server/internal/store"
	"cat-keeper/server/internal/testdb"
	"cat-keeper/server/internal/wechat"
)

// client 模拟一个小程序用户。默认每个请求都带上同一个 X-Dev-OpenID；
// token 不为空时改带 Authorization: Bearer（自建服务器模式）；header 是每个请求额外要带的请求头。
type client struct {
	t      *testing.T
	router http.Handler
	openid string
	token  string
	header map[string]string
}

// call 发一个请求。body 为 nil 时不带请求体；out 不为 nil 时把响应 JSON 解析进去。返回状态码。
func (c *client) call(method, path string, body any, out any) int {
	c.t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else if raw, ok := body.(string); ok {
		reader = bytes.NewReader([]byte(raw)) // 字符串原样发送，用来测试格式错误的 JSON
	} else {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, reader)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	} else if c.openid != "" {
		req.Header.Set("X-Dev-OpenID", c.openid)
	}
	for k, v := range c.header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	c.router.ServeHTTP(w, req)
	if out != nil && w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s 的响应不是期望的 JSON：%s", method, path, w.Body.String())
		}
	}
	return w.Code
}

// mustStatus 发请求并断言状态码。
func (c *client) mustStatus(want int, method, path string, body any, out any) {
	c.t.Helper()
	var raw json.RawMessage
	got := c.call(method, path, body, &raw)
	if got != want {
		c.t.Fatalf("%s %s 状态码 = %d，期望 %d，响应 %s", method, path, got, want, raw)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("解析 %s %s 的响应: %v", method, path, err)
		}
	}
}

// TestEndToEnd 按设计文档第 11 节的流程，从 HTTP 接口走一遍：两个模拟用户（爸爸、妈妈）。
func TestEndToEnd(t *testing.T) {
	gdb := testdb.Open(t, "httpapi")
	cfg := config.Config{Env: config.EnvDev, WXEnvID: "test-env", Reminder: config.ReminderTemplate{ID: "tpl-1"}}
	svc := service.New(store.New(gdb), service.Options{WXEnvID: cfg.WXEnvID, ReminderTemplateID: cfg.Reminder.ID, Log: discardLog})
	router := NewRouter(Deps{Cfg: cfg, Log: discardLog, Svc: svc})
	dad := &client{t: t, router: router, openid: "dev-dad"}
	mom := &client{t: t, router: router, openid: "dev-mom"}
	today := datex.Today(time.Now())

	// 1. 登录、设置称呼
	var me meDTO
	dad.mustStatus(200, "POST", "/session", nil, &me)
	if me.Role != "owner" || me.Household.Name != "我的家" {
		t.Fatalf("首次登录应该是自己家的主人：%+v", me)
	}
	dadHousehold := me.Household.ID
	dad.mustStatus(200, "PUT", "/me", map[string]string{"display_name": "爸爸"}, &me)
	if me.DisplayName != "爸爸" {
		t.Fatalf("称呼没改成功：%+v", me)
	}

	// 2. 建猫
	var pet petDTO
	dad.mustStatus(201, "POST", "/pets", map[string]any{
		"name": "福仔", "gender": "male", "birthday": "2023-05-01", "neutered": true,
	}, &pet)

	// 3. 记一次体内驱虫，同时设 90 天后的下次提醒
	var rec recordDTO
	dad.mustStatus(201, "POST", fmt.Sprintf("/pets/%d/records", pet.ID), map[string]any{
		"type": "deworm_internal", "occurred_on": today.String(), "weight_grams": 4850,
		"next_reminder": map[string]string{"due_on": today.AddDays(90).String()},
	}, &rec)

	// 4. 提醒列表里能看到这条提醒，带猫名
	var reminders struct{ Items []reminderDTO }
	dad.mustStatus(200, "GET", "/reminders?until="+today.AddDays(100).String(), nil, &reminders)
	if len(reminders.Items) != 1 || reminders.Items[0].PetName != "福仔" || reminders.Items[0].Title != "体内驱虫" {
		t.Fatalf("提醒列表不对：%+v", reminders.Items)
	}
	deworm := reminders.Items[0]

	// 5. 订阅授权记一次额度
	var credit struct{ Remaining int }
	dad.mustStatus(200, "POST", "/subscriptions", map[string]string{"template_id": "tpl-1"}, &credit)
	if credit.Remaining != 1 {
		t.Fatalf("额度 = %d，期望 1", credit.Remaining)
	}

	// 6. 完成提醒：记一条新的驱虫记录，同一个请求里把这条提醒标记为完成并关联它（小程序「记一笔」就是这样提交的）
	var done recordDTO
	dad.mustStatus(201, "POST", fmt.Sprintf("/pets/%d/records", pet.ID), map[string]any{
		"type": "deworm_internal", "occurred_on": today.String(), "done_reminder_ids": []uint64{deworm.ID},
	}, &done)
	var closed reminderDTO
	dad.mustStatus(200, "GET", fmt.Sprintf("/reminders/%d", deworm.ID), nil, &closed)
	if closed.Status != "done" || closed.DoneRecordID == nil || *closed.DoneRecordID != done.ID {
		t.Fatalf("完成提醒不对：%+v", closed)
	}
	dad.mustStatus(409, "PUT", fmt.Sprintf("/reminders/%d", deworm.ID), map[string]string{"title": "改不了"}, nil)

	// 不带请求体也能完成提醒（没有关联记录的情况）
	var checkup reminderDTO
	dad.mustStatus(201, "POST", "/reminders", map[string]any{
		"pet_id": pet.ID, "type": "checkup", "due_on": today.AddDays(10).String(),
	}, &checkup)
	dad.mustStatus(200, "POST", fmt.Sprintf("/reminders/%d/done", checkup.ID), nil, nil)

	// 7. 再称一次重，体重曲线有两个点
	dad.mustStatus(201, "POST", fmt.Sprintf("/pets/%d/records", pet.ID), map[string]any{
		"type": "weight", "occurred_on": today.AddDays(-30).String(), "weight_grams": 4500,
	}, nil)
	var weights struct{ Items []weightDTO }
	dad.mustStatus(200, "GET", fmt.Sprintf("/pets/%d/weights", pet.ID), nil, &weights)
	if len(weights.Items) != 2 || weights.Items[0].Grams != 4500 || weights.Items[1].Grams != 4850 {
		t.Fatalf("体重点不对：%+v", weights.Items)
	}

	// 8. 记录分页：每页 2 条，跟着 next_cursor 翻完 3 条
	var page struct {
		Items      []recordDTO
		NextCursor string `json:"next_cursor"`
	}
	dad.mustStatus(200, "GET", fmt.Sprintf("/pets/%d/records?limit=2", pet.ID), nil, &page)
	if len(page.Items) != 2 || page.NextCursor == "" {
		t.Fatalf("第一页不对：%+v", page)
	}
	dad.mustStatus(200, "GET", fmt.Sprintf("/pets/%d/records?limit=2&cursor=%s", pet.ID, page.NextCursor), nil, &page)
	if len(page.Items) != 1 || page.NextCursor != "" {
		t.Fatalf("第二页不对：%+v", page)
	}

	// 8.5 记一次就诊，带花费和医院：花费按类型汇总，医院出现在「常去的医院」里
	dad.mustStatus(201, "POST", fmt.Sprintf("/pets/%d/records", pet.ID), map[string]any{
		"type": "visit", "occurred_on": today.String(), "cost_cents": 26800, "hospital": "安安宠物医院",
	}, nil)
	var costs costsDTO
	dad.mustStatus(200, "GET", fmt.Sprintf("/pets/%d/costs", pet.ID), nil, &costs)
	if costs.Year != today.Year() || costs.TotalCents != 26800 || costs.Count != 1 ||
		len(costs.ByType) != 1 || costs.ByType[0].Type != "visit" || len(costs.Years) != 1 {
		t.Fatalf("花费汇总不对：%+v", costs)
	}
	var hospitals struct{ Items []string }
	dad.mustStatus(200, "GET", "/hospitals", nil, &hospitals)
	if len(hospitals.Items) != 1 || hospitals.Items[0] != "安安宠物医院" {
		t.Fatalf("常去的医院不对：%+v", hospitals.Items)
	}
	// 首页「小发现」的统计：到这里爸爸一共记了 4 笔（两次驱虫、一次称重、一次就诊），今天看过病
	var stats statsDTO
	dad.mustStatus(200, "GET", fmt.Sprintf("/pets/%d/stats", pet.ID), nil, &stats)
	if stats.RecordCount != 4 || stats.RecorderCount != 1 || stats.YearCostCents != 26800 ||
		stats.LastVisitOn == nil || !stats.LastVisitOn.Equal(today) ||
		stats.TopRecorder == nil || !stats.TopRecorder.IsMe || stats.TopRecorder.DisplayName != "爸爸" {
		t.Fatalf("小发现的统计不对：%+v", stats)
	}

	// 9. 邀请妈妈加入家庭
	var inv inviteDTO
	dad.mustStatus(201, "POST", "/household/invites", nil, &inv)
	mom.mustStatus(200, "POST", "/session", nil, nil)
	var preview invitePreviewDTO
	mom.mustStatus(200, "GET", "/household/invites/"+inv.Token, nil, &preview)
	if preview.Status != "valid" || preview.InviterName != "爸爸" {
		t.Fatalf("邀请预览不对：%+v", preview)
	}
	mom.mustStatus(200, "POST", "/household/join", map[string]string{"token": inv.Token}, &me)
	if me.Household.ID != dadHousehold || me.Role != "member" {
		t.Fatalf("加入后应该是爸爸家的家人：%+v", me)
	}
	var pets struct{ Items []petDTO }
	mom.mustStatus(200, "GET", "/pets", nil, &pets)
	if len(pets.Items) != 1 || pets.Items[0].ID != pet.ID {
		t.Fatalf("妈妈加入后应该能看到福仔：%+v", pets.Items)
	}
	mom.mustStatus(403, "POST", "/household/invites", nil, nil) // 家人不能邀请别人

	// 9.5 家人动态：爸爸记了一笔，妈妈收到一条未读消息；打开消息页后全部已读
	dad.mustStatus(201, "POST", fmt.Sprintf("/pets/%d/records", pet.ID), map[string]any{
		"type": "checkup", "occurred_on": today.String(), "title": "年度体检",
	}, nil)
	var unread struct{ Count int }
	mom.mustStatus(200, "GET", "/messages/unread", nil, &unread)
	if unread.Count != 1 {
		t.Fatalf("妈妈的未读消息 = %d，期望 1", unread.Count)
	}
	var inbox struct{ Items []messageDTO }
	mom.mustStatus(200, "GET", "/messages", nil, &inbox)
	if len(inbox.Items) != 1 || inbox.Items[0].Content != "爸爸给福仔记了一笔「年度体检」" || inbox.Items[0].Read {
		t.Fatalf("妈妈的消息不对：%+v", inbox.Items)
	}
	mom.mustStatus(204, "POST", "/messages/read", nil, nil)
	mom.mustStatus(200, "GET", "/messages/unread", nil, &unread)
	if unread.Count != 0 {
		t.Fatalf("标记已读后未读数 = %d", unread.Count)
	}

	// 10. 爸爸把妈妈移出家庭后，妈妈的请求立刻失效
	var household householdDetailDTO
	dad.mustStatus(200, "GET", "/household", nil, &household)
	if len(household.Members) != 2 {
		t.Fatalf("家庭成员应该有 2 人：%+v", household.Members)
	}
	var momID uint64
	for _, m := range household.Members {
		if !m.IsMe {
			momID = m.UserID
		}
	}
	dad.mustStatus(204, "DELETE", fmt.Sprintf("/household/members/%d", momID), nil, nil)
	mom.mustStatus(401, "GET", "/pets", nil, nil)

	// 11. 删除记录
	dad.mustStatus(204, "DELETE", fmt.Sprintf("/records/%d", rec.ID), nil, nil)
	dad.mustStatus(404, "GET", fmt.Sprintf("/records/%d", rec.ID), nil, nil)

	// 12. 主人改家庭名称；「我的」页查推送额度（第 5 步授权过一次）
	dad.mustStatus(200, "PUT", "/household", map[string]string{"name": "福仔的家"}, &household)
	if household.Name != "福仔的家" {
		t.Fatalf("家庭名称没改成功：%+v", household)
	}
	var sub struct {
		Enabled   bool
		Remaining int
		Max       int
	}
	dad.mustStatus(200, "GET", "/subscriptions", nil, &sub)
	if !sub.Enabled || sub.Remaining != 1 || sub.Max != 50 {
		t.Fatalf("推送额度不对：%+v", sub)
	}

	// 13. 注销账号：家里只剩爸爸，整个家庭的数据都删掉；再进来是一个新的空家庭
	dad.mustStatus(204, "DELETE", "/me", nil, nil)
	dad.mustStatus(401, "GET", "/pets", nil, nil)
	dad.mustStatus(200, "POST", "/session", nil, &me)
	if me.Household.ID == dadHousehold {
		t.Fatalf("注销后重新进入应该是新的家庭：%+v", me)
	}
	dad.mustStatus(200, "GET", "/pets", nil, &pets)
	if len(pets.Items) != 0 {
		t.Fatalf("新家庭里不应该有猫：%+v", pets.Items)
	}
}

// TestRequestErrors 检查格式错误的请求得到清楚的 400。
func TestRequestErrors(t *testing.T) {
	gdb := testdb.Open(t, "httpapi")
	cfg := config.Config{Env: config.EnvDev}
	svc := service.New(store.New(gdb), service.Options{Log: discardLog})
	dad := &client{t: t, router: NewRouter(Deps{Cfg: cfg, Log: discardLog, Svc: svc}), openid: "dev-dad"}

	// 没调过 /session 的用户访问业务接口：401，前端收到后会自动登录再重试
	dad.mustStatus(401, "GET", "/pets", nil, nil)
	dad.mustStatus(200, "POST", "/session", nil, nil)

	var body errorBody
	// 没开启微信登录（云托管模式）时，/login 明确告诉前端服务器不支持
	dad.mustStatus(501, "POST", "/login", map[string]string{"code": "x"}, &body)
	if body.Code != "LOGIN_DISABLED" {
		t.Fatalf("错误码 = %s，期望 LOGIN_DISABLED", body.Code)
	}
	dad.mustStatus(400, "POST", "/pets", `{"name":`, &body)
	if body.Code != "INVALID_JSON" {
		t.Fatalf("错误码 = %s，期望 INVALID_JSON", body.Code)
	}
	dad.mustStatus(400, "POST", "/pets", `{"name":"福仔","birthday":"2023/05/01"}`, &body)
	if body.Code != "INVALID_ARGUMENT" || body.Message != "日期格式应为 YYYY-MM-DD" {
		t.Fatalf("日期格式错误的提示不对：%+v", body)
	}
	dad.mustStatus(404, "GET", "/pets/abc", nil, nil)
	dad.mustStatus(404, "GET", "/pets/999", nil, nil)
}

// fakeExchanger 是 service.CodeExchanger 的假实现：code「code-xxx」换出 openid「wx-xxx」，其他 code 当作无效。
type fakeExchanger struct{}

func (fakeExchanger) Code2Session(ctx context.Context, code string) (string, error) {
	if name, ok := strings.CutPrefix(code, "code-"); ok {
		return "wx-" + name, nil
	}
	return "", wechat.ErrInvalidCode
}

// TestWXLogin 自建服务器模式：用 wx.login 的 code 换 token，之后凭 token 访问；X-WX-OPENID 不再被信任。
func TestWXLogin(t *testing.T) {
	gdb := testdb.Open(t, "httpapi")
	cfg := config.Config{Env: config.EnvDev, WXAppID: "wx-app", WXAppSecret: "secret", SessionSecret: strings.Repeat("k", 32)}
	svc := service.New(store.New(gdb), service.Options{Login: fakeExchanger{}, TokenSecret: cfg.SessionSecret, Log: discardLog})
	router := NewRouter(Deps{Cfg: cfg, Log: discardLog, Svc: svc})
	anon := &client{t: t, router: router} // 还没登录，不带任何身份

	// 1. 用 code 换 token：第一次登录的人是自己家的主人
	var dad loginDTO
	anon.mustStatus(200, "POST", "/login", map[string]string{"code": "code-dad"}, &dad)
	if dad.Token == "" || dad.Me.Role != "owner" || dad.Me.Household.Name != "我的家" {
		t.Fatalf("登录结果不对：%+v", dad)
	}

	// 2. 凭 token 访问业务接口
	var me meDTO
	(&client{t: t, router: router, token: dad.Token}).mustStatus(200, "GET", "/me", nil, &me)
	if me.UserID != dad.Me.UserID {
		t.Fatalf("token 对应的用户不对：%+v", me)
	}

	// 3. 同一个人再登录还是自己；另一个人登录有自己的家，看不到别人的
	var again, mom loginDTO
	anon.mustStatus(200, "POST", "/login", map[string]string{"code": "code-dad"}, &again)
	anon.mustStatus(200, "POST", "/login", map[string]string{"code": "code-mom"}, &mom)
	if again.Me.UserID != dad.Me.UserID || mom.Me.Household.ID == dad.Me.Household.ID {
		t.Fatalf("身份对不上：dad %+v，again %+v，mom %+v", dad.Me, again.Me, mom.Me)
	}

	// 4. 服务前面没有微信网关，X-WX-OPENID 谁都能写，不能当成身份；改过的 token 也不行
	(&client{t: t, router: router, header: map[string]string{"X-WX-OPENID": "wx-dad"}}).mustStatus(401, "GET", "/me", nil, nil)
	(&client{t: t, router: router, token: dad.Token + "x"}).mustStatus(401, "GET", "/me", nil, nil)

	// 5. code 无效、没传 code
	var body errorBody
	anon.mustStatus(401, "POST", "/login", map[string]string{"code": "used-code"}, &body)
	if body.Code != "LOGIN_CODE_INVALID" {
		t.Fatalf("错误码 = %s，期望 LOGIN_CODE_INVALID", body.Code)
	}
	anon.mustStatus(400, "POST", "/login", map[string]string{}, &body)
	if body.Code != "INVALID_ARGUMENT" {
		t.Fatalf("错误码 = %s，期望 INVALID_ARGUMENT", body.Code)
	}
}

// TestStreetCatsRoutes 使用实际路由和真实 MySQL 验证街猫读写权限。
func TestStreetCatsRoutes(t *testing.T) {
	gdb := testdb.Open(t, "httpapi")
	st := store.New(gdb)
	cfg := config.Config{Env: config.EnvDev}
	svc := service.New(st, service.Options{Log: discardLog})
	router := NewRouter(Deps{Cfg: cfg, Log: discardLog, Svc: svc})
	owner := &client{t: t, router: router, openid: "dev-street-owner"}
	outsider := &client{t: t, router: router, openid: "dev-street-outsider"}
	unregistered := &client{t: t, router: router, openid: "dev-street-unregistered"}
	anonymous := &client{t: t, router: router}

	var me meDTO
	owner.mustStatus(200, "POST", "/session", nil, &me)
	// 只创建用户行，不调用 Bootstrap；该用户从未加入家庭。
	user := &model.User{OpenID: outsider.openid}
	if err := st.CreateUser(context.Background(), user); err != nil {
		t.Fatal(err)
	}
	outsider.mustStatus(401, "GET", "/pets", nil, nil)

	input := map[string]any{
		"nickname": "小橘", "location": "公园", "foundDate": "2026-12-05",
		"description": "橘色短毛", "userId": user.ID, "user_id": user.ID,
	}
	var created service.StreetCatDTO
	owner.mustStatus(201, "POST", "/street-cats", input, &created)
	if created.ID == 0 || created.UserID != me.UserID || created.Nickname != "小橘" {
		t.Fatalf("创建结果不对或记录者可被伪造：%+v", created)
	}
	path := fmt.Sprintf("/street-cats/%d", created.ID)
	var stored repo.StreetCat
	if err := gdb.First(&stored, created.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.UserID != me.UserID {
		t.Fatalf("数据库记录者 = %d，期望 %d", stored.UserID, me.UserID)
	}

	// 已注册无家庭用户和未注册身份都可以读取全局列表和详情。
	for _, reader := range []*client{outsider, unregistered} {
		var list service.StreetCatListResult
		reader.mustStatus(200, "GET", "/street-cats", nil, &list)
		if list.Total != 1 || len(list.Cats) != 1 || list.Cats[0].ID != created.ID {
			t.Fatalf("全局列表不对：%+v", list)
		}
		var cat service.StreetCatDTO
		reader.mustStatus(200, "GET", path, nil, &cat)
		if cat.ID != created.ID || cat.UserID != me.UserID {
			t.Fatalf("全局详情不对：%+v", cat)
		}
	}

	// 缺少微信身份时连读取也不允许；未注册身份只能读，所有写方法均返回 401。
	for _, tc := range []struct {
		client *client
		code   string
	}{
		{anonymous, "UNAUTHORIZED"},
		{unregistered, "NOT_REGISTERED"},
	} {
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			target := path
			if method == "POST" {
				target = "/street-cats"
			}
			var body errorBody
			tc.client.mustStatus(401, method, target, input, &body)
			if body.Code != tc.code {
				t.Fatalf("%s 错误码 = %s，期望 %s", method, body.Code, tc.code)
			}
		}
	}
	anonymous.mustStatus(401, "GET", "/street-cats", nil, nil)
	anonymous.mustStatus(401, "GET", path, nil, nil)

	// 其他已注册用户不能修改或删除，即使伪造请求体里的记录者。
	input["userId"], input["user_id"] = me.UserID, me.UserID
	input["nickname"] = "不应生效"
	for _, method := range []string{"PUT", "DELETE"} {
		var body errorBody
		outsider.mustStatus(403, method, path, input, &body)
		if body.Code != "STREET_CAT_FORBIDDEN" {
			t.Fatalf("错误码 = %s，期望 STREET_CAT_FORBIDDEN", body.Code)
		}
	}
	var unchanged service.StreetCatDTO
	owner.mustStatus(200, "GET", path, nil, &unchanged)
	if unchanged.Nickname != created.Nickname || unchanged.UserID != me.UserID {
		t.Fatalf("越权请求改变了记录：%+v", unchanged)
	}

	input["nickname"] = "大橘"
	var updated service.StreetCatDTO
	owner.mustStatus(200, "PUT", path, input, &updated)
	if updated.Nickname != "大橘" || updated.UserID != me.UserID {
		t.Fatalf("本人更新失败：%+v", updated)
	}
	owner.mustStatus(204, "DELETE", path, nil, nil)
	owner.mustStatus(404, "GET", path, nil, nil)

	// 无家庭用户仍可完成自己的创建、更新、删除，且不会隐式建家庭。
	var own service.StreetCatDTO
	outsider.mustStatus(201, "POST", "/street-cats", input, &own)
	if own.ID == 0 || own.UserID != user.ID {
		t.Fatalf("无家庭用户创建失败：%+v", own)
	}
	ownPath := fmt.Sprintf("/street-cats/%d", own.ID)
	owner.mustStatus(200, "GET", ownPath, nil, nil)
	owner.mustStatus(403, "PUT", ownPath, input, nil)
	owner.mustStatus(403, "DELETE", ownPath, nil, nil)
	input["nickname"] = "小白"
	outsider.mustStatus(200, "PUT", ownPath, input, &updated)
	if updated.Nickname != "小白" || updated.UserID != user.ID {
		t.Fatalf("无家庭用户更新失败：%+v", updated)
	}
	outsider.mustStatus(204, "DELETE", ownPath, nil, nil)
	outsider.mustStatus(404, "GET", ownPath, nil, nil)
	outsider.mustStatus(401, "GET", "/pets", nil, nil)

	for table, want := range map[string]int64{
		"users": 2, "households": 1, "household_members": 1, "street_cats": 0,
	} {
		var count int64
		if err := gdb.Table(table).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != want {
			t.Fatalf("%s 行数 = %d，期望 %d；街猫请求不应隐式注册或建家庭", table, count, want)
		}
	}
}
