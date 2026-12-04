# 我家猫的日记簿（cat-keeper）

养猫健康管家微信小程序：猫咪档案，疫苗、驱虫、体检、就诊、称重记录，到期提醒（订阅消息），体重曲线，家人共享。

设计文档和任务清单在 `../.comate/specs/cat-keeper/`。

| 目录 | 内容 |
|---|---|
| `server/` | Go 后端：Gin + GORM + MySQL，部署到微信云托管 |
| `miniprogram/` | 原生微信小程序：TypeScript + SCSS |
| `docker-compose.yml` | 本地开发用的 MySQL 8.0（端口 127.0.0.1:3307） |

## 本地开发

### 1. 启动 MySQL

```bash
docker compose up -d          # 第一次会拉镜像
docker compose ps             # STATUS 显示 healthy 就可以用了
```

### 2. 启动后端

```bash
cd server
cp .env.example .env          # 按需修改，默认值就能在本地跑
set -a && source .env && set +a
go run ./cmd/server
curl http://127.0.0.1:8090/healthz
```

- 本地端口是 **8090**：本机 8080 被 JustDoIt 的 Adminer 容器占用了。
- 启动时自动建库、执行 `migrations/` 里的迁移。
- 连接、建库和建表使用 `utf8mb4_unicode_520_ci`，兼容 MySQL 5.7/8.0，也能区分名字里的不同 emoji；云端数据库版本以实际环境为准。已有库表不会被自动转换排序规则。
- 本地没有微信网关，用 `X-Dev-OpenID` 模拟身份（只有 `APP_ENV=dev` 时有效）：

```bash
curl -X POST -H 'X-Dev-OpenID: dev-dad' http://127.0.0.1:8090/api/v1/session
```

### 3. 跑测试

```bash
cd server
gofmt -l .                    # 没有输出说明格式都对
go vet ./...
TEST_MYSQL_DSN='root:catkeeper-dev@tcp(127.0.0.1:3307)/' go test ./...
```

不设置 `TEST_MYSQL_DSN` 时，集成测试会自动跳过，只跑单元测试。集成测试使用 `cat_keeper_test_*` 库，每个测试开始前清空数据，不会碰开发库 `cat_keeper`。

### 4. 打开小程序

```bash
cd miniprogram
npm install
npx tsc --noEmit              # 类型检查，没有输出说明通过
npm test                      # utils/date.ts、utils/format.ts、utils/tips.ts 的单元测试（Node 自带的 node:test）
```

1. 用微信开发者工具「导入项目」，目录选 `miniprogram/`（`project.config.json` 里已经指定源码在 `src/` 和小程序的 AppID）。`wx.login` 换真实身份要用这个真实的 AppID；只用模拟身份时，也可以换成测试号 `touristappid`。
2. 右上角「详情 → 本地设置」勾选 **不校验合法域名**，否则 `wx.request` 连不上本机的 Go 服务。
3. `src/config.ts` 里 `devMode: true` 时，请求发到 `devBaseUrl`（电脑的局域网 IP，模拟器和手机都能用；换网络后用 `ipconfig getifaddr en0` 查新 IP 再改）。身份由 `devWxLogin` 决定：`true` 用 `wx.login` 换真实的微信身份（后端要开启微信登录，见下面第 5 节），`false` 用 `X-Dev-OpenID` 模拟。
4. 真机预览：手机连和电脑同一个 Wi-Fi；扫码打开后点右上角「··· → 开发调试 → 打开调试」，小程序会重启，之后才不校验域名。iPhone 还要在「设置 → 隐私与安全性 → 本地网络」里打开微信。
5. 一个人测试「邀请家人」（先把 `devWxLogin` 改成 `false`，「我的 → 开发模式」里才有「模拟用户」）：默认用户点「生成邀请码」（自动复制）→「模拟用户」换成另一个名字，比如 `dev-mom` →「输入邀请码」粘贴，会打开和点分享卡片一样的邀请页。
6. 开发模式下图片（记录照片、猫的头像）传到自己的后端，存在电脑上的 `server/data/uploads/`（见下面第 5 节「照片存在哪」）。订阅授权依赖订阅消息模板，填好 `config.ts` 里的 `reminderTemplateId` 后才会弹。填了 `envId` 之后图片改传云存储。

### 5. 用自己的电脑当服务器给家人用（真实微信身份）

还没上云托管时，体验版也可以连电脑上的后端，每个人用自己的微信登录：小程序调 `wx.login` 拿到一次性 code，后端用 AppID + AppSecret 调微信的 code2Session 换出 openid，再签发一个 token（有效期 24 小时，过期后小程序会自动重新登录）。

1. 小程序后台「开发管理 → 开发设置 → 开发者 ID」生成 AppSecret（要管理员扫码），填进 `server/.env` 的 `WX_APPSECRET`。`WX_APPID` 和 `SESSION_SECRET`（签 token 的密钥，`openssl rand -hex 32` 生成）也要填。AppSecret 只放在 `.env` 里，不要写进小程序代码或提交到代码库。
2. 重启后端，日志里出现「已开启微信登录」。
3. `src/config.ts` 里 `devWxLogin: true`，上传体验版。
4. 家人的手机和电脑连同一个 Wi-Fi，打开体验版后同样要「开发调试 → 打开调试」。每个人第一次进来是自己的空家庭，首页会弹窗请他设置称呼（可以直接用微信昵称，也可以跳过）；主人在「我的」里邀请家人加入。

小程序拿不到微信昵称：微信不允许直接读取，称呼输入框用的是 `<input type="nickname">`，用户点进去时键盘上方会出现他的微信昵称，点一下才会填进来。第一次点进去时微信会弹出官方的隐私授权弹窗。这要求小程序后台的用户隐私保护指引里声明了「收集你的昵称、头像」（见下面「部署到微信云托管」第 7 步），不然微信会禁用昵称填写。开发者工具对这个输入框模拟得不完整，要在手机上试。

注意：
- 开启后后端不再认 `X-WX-OPENID`（服务前面没有微信网关，谁都能伪造）。`APP_ENV=dev` 时仍然接受 `X-Dev-OpenID`，方便用 curl 调试，但同一个 Wi-Fi 下的人也能用它冒充别人，所以只适合家里测试。
- 只能在同一个 Wi-Fi 下用。正式版的请求只能发到配置过的 HTTPS 域名（要备案），见下面「部署到微信云托管」。
- 登录失败、后端日志里是 errcode 40164（IP 不在白名单）时，到「开发管理 → 开发设置 → 开发者 ID → IP 白名单」里加上电脑的公网出口 IP，或者关掉白名单。

照片存在哪：还没开通云存储时，小程序用 `wx.uploadFile` 把压缩后的图片传到 `POST /api/v1/files`，后端存进 `UPLOAD_DIR`（`APP_ENV=dev` 时默认是启动目录下的 `data/uploads/`，也就是 `server/data/uploads/`），数据库里记的是 `local://records/xxx.jpg` 这样的 ID。启动日志里的「已开启本地图片存储」会打印这个目录的完整路径。
- 图片不在代码库里（`.gitignore` 忽略了 `server/data/`），也不在 MySQL 里：换电脑、清理磁盘前，把这个目录和数据库一起备份。
- 打开图片的地址是 `http://电脑的地址/files/records/xxx.jpg`，不用登录（`<image>` 组件带不了请求头），文件名是 32 位随机数，没见过地址的人猜不到。地址由后端按请求里的 Host 拼出来，电脑换了 IP 不用改数据。
- 手机上选图用的 `wx.chooseMedia` 也要在用户隐私保护指引里声明「收集你选中的照片或视频信息」（同一个第 7 步），没声明时体验版里选不了图。
- 以后开通云存储：填好小程序的 `envId` 和后端的 `WX_ENV_ID`，新图片就传云存储。已经存在电脑上的照片不会自动搬到云上，上云托管前要单独迁移。

### 6. 界面自动化测试

用微信官方的 [miniprogram-automator](https://developers.weixin.qq.com/miniprogram/dev/devtools/auto/) 通过开发者工具操作小程序，按真实使用顺序走一遍核心流程：

1. 第一次进来设称呼，问候语带上称呼；
2. 建猫，首页提示快到的生日；
3. 记一笔驱虫并设下次提醒，首页「待办提醒」出现；
4. 完成提醒；
5. 记就诊，再记一笔时出现「常去的医院」；
6. 猫咪档案的花费卡片；
7. 首页「小发现」里有今天就诊、记了几笔的句子，点一下换下一条；
8. 记一笔称重并加一张照片，照片传到测试后端，记录详情里能看到；长按照片可以保存到手机；
9. 在记录页长按一条记录，选「删除」并确认后列表少一条，「长按可以…」的提示不再显示；
10. 用邀请让家人加入，「我的」页有两位家人；
11. 全程页面脚本没有报错。

准备：MySQL 在跑（`docker compose up -d`）、装了 Go、微信开发者工具已登录，并在「设置 → 安全设置」里打开了**服务端口**。

```bash
cd miniprogram
npm run e2e          # 大约 1 分钟，期间别操作开发者工具
```

- 测试自己起一个后端：端口 8091、数据库 `cat_keeper_e2e`，每次运行用新的身份，不碰开发库，也不用清库。测试上传的图片存在 `server/bin/e2e-uploads/`。端口被占用时会直接报错，换端口用 `E2E_PORT`。
- 小程序里的 `wx.request`、`wx.uploadFile`、`wx.login` 会被临时换掉：请求改发到测试后端，用 `X-Dev-OpenID` 模拟用户，不走真实的微信登录。选图的 `wx.chooseMedia` 换成直接返回一张写进小程序用户目录的 1×1 图片。跑完会把换掉的接口和改过的本地缓存（当前的猫、问过称呼）恢复原样。
- 两个自动化接口的限制，测试里绕过去了：自定义组件在自动化接口里的标签名是组件路径，要给组件加 `id` 才能选中；`tap` 不会让 `form-type="submit"` 的按钮提交表单，要直接触发表单的 `submit` 事件。
- 键盘上的微信昵称、分享卡片、订阅授权这几样，开发者工具模拟不了，要在手机上试。
- `src/config.ts` 的 `devBaseUrl` 要么连得上、要么马上报错：小程序启动时会先用它登录一次，那时 `wx.request` 还没被换掉。电脑换了网络、IP 变了以后，这次登录要等 10 秒超时，第一步会等不到称呼弹窗、后面全部失败。先按「打开小程序」第 3 条改成新的 IP。

### 本地开发遇到过的问题

- **8080 端口被占用**：OrbStack 启动时会自动拉起 JustDoIt 的几个容器（`personal-ai-*`），其中 Adminer 占用了 8080，所以本地后端改用 8090。不需要它们时可以 `docker stop personal-ai-backend personal-ai-adminer personal-ai-redis personal-ai-postgres`。
- **`go mod tidy` 下载失败（connection reset）**：goproxy.cn 偶尔断连，重试或临时设置 `GOPROXY=https://goproxy.cn,https://goproxy.io,direct`。
- **小程序不支持 `PATCH`**：`wx.request` 和 `callContainer` 的 method 只有 GET、POST、PUT、DELETE 等，所以修改类接口都用 `PUT`。
- **组件类型参数**：`miniprogram-api-typings` 4.x 的 `Component<数据, 属性, 方法, behaviors>` 第四个参数是 behaviors，devkit 模板里的 `ComponentOther` 写法在这个版本下编译不过，`weight-chart` 组件按 4.x 的写法传 `[]`。
- **页面报 `module '@swc/runtime/_array_without_holes.js' is not defined`**：开发者工具（Stable 2.02.2608070）的增强编译会把数组展开（`[a, ...b]`、`Math.max(...arr)`）编译成 `_to_consumable_array`，但它依赖的 `_array_without_holes` 没被打包进来，用到展开的页面一打开就报错。所以小程序代码里不用数组展开，改用 `concat`、`reduce` 等写法。对象展开 `{ ...obj }` 也要靠编译器的辅助函数，没验证过，同样先不用。
- **横向 `scroll-view` 的边距不能加在它自己身上**：基础库给 `scroll-view` 设了 `width: 100%`，再加左右 padding 就比屏幕宽，最右边一项被切掉；负责滚动和裁剪的是它里面的一层节点，padding 范围里的内容（比如选中头像的外圈）也会被切掉。做法是在里面套一层 `display: inline-block` 的 track，padding 加在 track 上，最后一项去掉 `margin-right`。见首页头像横排和记录页的筛选条。

## 接口一览

前缀 `/api/v1`，JSON。错误响应统一为 `{"code":"PET_NOT_FOUND","message":"猫咪不存在"}`。
除 `/session`、`/login` 外，所有接口都要求已登录并属于某个家庭。

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | /session | 找或建用户和默认家庭 |
| POST | /login | 自建服务器模式：`{code}` 用 `wx.login` 的 code 换 `{token, me}`（同时找或建用户和家庭），之后的请求带 `Authorization: Bearer <token>`。没配置 `WX_APPSECRET` 时返回 501 `LOGIN_DISABLED`；code 无效或用过返回 401 `LOGIN_CODE_INVALID` |
| GET、PUT、DELETE | /me | 当前用户；PUT 改称呼 `display_name`；DELETE 注销账号（家里还有别人时只删自己，主人转给最早加入的家人；家里只剩自己时删除整个家庭的数据） |
| GET、PUT | /household | 家庭和成员；PUT `{name}` 主人改家庭名称 |
| POST | /household/invites | 主人生成邀请（48 小时、一次性） |
| GET | /household/invites/:token | 邀请预览，`status` 为 valid / expired / used / joined |
| POST | /household/join | `{token}` 加入家庭 |
| DELETE | /household/members/:userId | 主人移除成员；传自己的 id 表示退出 |
| GET、POST | /pets | 列表（`?archived=1` 看已归档）、新建；同一个家里没归档的猫不能重名（409 `PET_NAME_TAKEN`） |
| GET、PUT | /pets/:id | 详情、修改（PUT 提交完整表单） |
| POST | /pets/:id/archive、/pets/:id/unarchive | 归档（同时取消待办提醒）、取消归档 |
| GET、POST | /pets/:id/records | 记录列表（`?type=&cursor=&limit=`）、新建（可带 `next_reminder`，以及 `done_reminder_ids`：同一个事务里把这些待办提醒标记为完成） |
| GET | /pets/:id/weights | 体重点（`?days=365`） |
| GET | /pets/:id/costs | 一只猫一年的花费（`?year=2026`，不传是今年）：合计、按类型汇总（金额从高到低），以及有花费记录的年份 |
| GET | /pets/:id/stats | 首页「小发现」用的统计：一共记了几笔、几个人记过、记得最多的家人（并列或已离开家庭时为 null）、最近一次就诊日期、今年的花费合计。体重趋势和年龄由小程序用已有数据计算 |
| GET、PUT、DELETE | /records/:id | 详情、修改（完整表单）、删除 |
| GET | /hospitals | 家里记过的医院，去掉重复，最近去过的在前（最多 8 家），记一笔时点一下就能填上 |
| POST | /files | 上传一张图片（multipart 表单：`file` 是图片，`kind` 是 `records` 或 `avatars`），返回 `{file_id}`，是能直接显示的地址，保存记录或猫咪资料时原样提交。只接受 JPG、PNG、WebP，最大 10MB；没开启本地存储时返回 501 `UPLOAD_DISABLED` |
| GET | /files/:kind/:name | 读取本地存储的图片。不在 `/api/v1` 下、不要求登录 |
| GET、POST | /reminders | 列表（`?status=pending&until=YYYY-MM-DD`）、单独新建 |
| GET、PUT | /reminders/:id | 详情；PUT 改 `title` 或 `due_on`（只改传了的字段） |
| POST | /reminders/:id/done、/reminders/:id/cancel | 完成（可带 `record_id`）、取消 |
| GET、POST | /subscriptions | GET 查推送额度 `{enabled, remaining, max}`；POST `{template_id}` 记一次订阅授权，返回剩余额度 |
| GET | /messages | 站内消息，最新的在前（`?cursor=&limit=`）。提醒到期由每天 9 点的任务生成；家人记了一笔、完成或取消了提醒时，其他家人各收到一条 |
| GET | /messages/unread | 未读消息数 `{count}` |
| POST | /messages/read | 把我的消息全部标记为已读 |

和设计文档的差异：
- 小程序的 `wx.request` 和 `callContainer` 不支持 `PATCH` 方法，所以 `/me` 和 `/reminders/:id` 的修改改用 `PUT`。
- 猫和记录的修改也用 `PUT`，提交完整表单（整体替换）。

## 部署到微信云托管

前提：已经注册个人主体小程序，并在小程序后台开通了微信云托管。

1. **建环境和数据库**：在云托管控制台创建环境并开通 MySQL，记下环境 ID。
2. **建服务**：服务名 `cat-keeper-api`。部署方式选「代码上传」或关联代码仓库，构建目录选 `server/`，使用其中的 `Dockerfile`。
3. **服务设置**：
   - 端口填 **8080**；
   - 最小实例数 **1**（提醒任务在容器里定时运行，实例数为 0 时不会执行）；
   - 规格 0.25 核 / 0.5G 足够；
   - **关闭公网访问**。这一步关系到安全：小程序经 `callContainer` 发来的请求，`X-WX-OPENID` 由微信网关写入；开着公网访问的话，任何人都能自己伪造这个 header。
4. **环境变量**：

   | 变量 | 值 |
   |---|---|
   | `APP_ENV` | `prod`（镜像里已默认） |
   | `MYSQL_ADDRESS`、`MYSQL_USERNAME`、`MYSQL_PASSWORD` | 开通 MySQL 后通常自动注入；没有的话手动填 |
   | `MYSQL_DATABASE` | `cat_keeper` |
   | `WX_ENV_ID` | 云托管环境 ID |
   | `WX_REMINDER_TEMPLATE_ID` | 订阅消息模板 ID |
   | `WX_REMINDER_KEY_TITLE`、`WX_REMINDER_KEY_DATE`、`WX_REMINDER_KEY_PET` | 模板里三个字段的名字，见下一节 |
   | `WX_MINIPROGRAM_STATE` | 用体验版时填 `trial`，正式发布后改为 `formal` |
   | `WX_APPID`、`WX_APPSECRET`、`SESSION_SECRET` | 留空。填了 `WX_APPSECRET` 会切到自建服务器模式，不再认网关写入的 `X-WX-OPENID` |

   小程序这边把 `src/config.ts` 的 `devMode` 改成 `false`，请求改走 `callContainer`，填好 `envId`。

5. **开放接口服务**：在云托管控制台开启，并加入 `/cgi-bin/message/subscribe/send` 和 `/tcb/batchdeletefile`。开启后服务里用 `http://api.weixin.qq.com` 调用，不需要 access_token。
6. **对象存储权限**：设为「所有用户可读，仅创建者可写」，家人之间才能看到彼此上传的照片。
7. **用户隐私保护指引**：在小程序后台「设置 → 服务内容声明 → 用户隐私保护指引」里声明三项：「收集你选中的照片或视频信息」（选头像、上传病历照片用的 `wx.chooseMedia`），「相册（仅写入）权限」（长按照片保存到手机用的 `wx.saveImageToPhotosAlbum`），和「收集你的昵称、头像」（设置称呼的输入框 `<input type="nickname">`）。没声明的接口和组件会被直接禁用；声明后，用户第一次用到时微信会自动弹出官方的隐私授权弹窗，代码里不用另外处理。剪切板只在开发模式的「生成邀请码」里用到，正式版不用声明。
8. **检查**：服务日志里出现「数据库迁移完成」「HTTP 服务启动」两行，说明启动成功。

### 订阅消息模板

在小程序后台「订阅消息」里选一个待办提醒类的模板。后端会填三个字段：

| 配置项 | 填什么 | 字段类型要求 |
|---|---|---|
| `WX_REMINDER_KEY_TITLE` | 提醒标题，如「体内驱虫」 | `thing`（最多 20 字，超出会被截断） |
| `WX_REMINDER_KEY_DATE` | 到期日期，如「2026年11月27日」 | `date` |
| `WX_REMINDER_KEY_PET` | 猫的名字 | `thing` |

字段名（如 `thing1`、`date2`）在「我的模板 → 详情」里能看到。模板字段类型和上表不一致时，推送会失败，日志里会有微信返回的 errcode。

## 约定

- 数据库里 `DATETIME` 一律存 UTC；`DATE`（生日、记录日期、提醒日期）是北京时间的日历日期，接口里格式为 `YYYY-MM-DD`。
- 体重用克、花费用分，都是整数。
- 提醒在到期当天北京时间 9:00 处理：给每个家人写一条站内消息；配置了订阅消息模板时，再给有额度的家人推送微信通知。服务启动时会补跑一次。新建或改到今天及以前的提醒不发（用户刚操作过）。过期超过 7 天的提醒只写站内消息、不推送。站内消息保留半年。
- 所有代码注释用中文，解释「为什么」（见工作区 `CLAUDE.md`）。
