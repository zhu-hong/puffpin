# 暴风资源订阅：卡片拖动排序

日期：2026-12-09
状态：已实施（2026-12-09）
关联：`docs/superpowers/specs/2026-12-05-fengbao-subscription-design.md`（订阅功能本体）、`docs/superpowers/specs/2026-12-05-api-response-protocol-design.md`（接口协议）

## 为什么


## 最终行为

- 整张卡片都是拖动区域，不加手柄，也没有新增按钮；下载、复制、播放、删除按钮照常可点。
- 键盘：卡片本身可聚焦，空格拿起、方向键移动、空格放下、Esc 取消；焦点在卡片内的按钮上时，空格/回车交给控件本身，不会拿起卡片。
- 顺序写进 `subscriptions.json`，重启、Wails 窗口、浏览器、局域网设备一致。新订阅仍排最前，刷新订阅不改变位置。
- 保存失败时先恢复本地旧顺序，再重新拉取服务端顺序；提示「订阅顺序已变化，请刷新后重试」。

## 存储

- `subscriptions.json` 的文件版本（JSON 键 `version`）是 3，`subscriptions` 数组的顺序就是显示顺序。
- `List()` 不再排序；`Put()` 已存在则原位替换、新订阅插到最前；`Delete()` 保持其余元素的相对顺序。
- `Store.Reorder(ids)` 要求 ids 是当前全部订阅 id 的一个排列；数量、重复、未知 id 任一不符都返回 `ErrBadOrder`，不写文件、不改内存。

## 接口

```
PUT /api/bf/subscriptions/order   {"ids":[161114,128536]}
```

- 成功 204，无 body。
- body 不是合法 JSON 对象，或 ids 与现有订阅不一致：400 `bad_request`，后者 message 是「订阅顺序已变化，请刷新后重试」。
- `Access-Control-Allow-Methods` 包含 `PUT`，否则 Wails 窗口和浏览器里的排序请求会在 CORS 预检被拦下。
- 前端通过 `reorderSubscriptions(ids)` 调用；成功不重新拉取，失败回滚并 revalidate。

## 限制与取舍

- version 1 文件在第一次写入之前不会主动升级；读取时临时按创建时间倒序计算，行为与升级前一致。
- 多台设备同时排序时，后提交的保存可能因为 ids 对不上而失败，需要刷新后重试，不做自动合并。
- 整卡拖动的代价：按住按钮移动超过 8px 会被当成拖动，点击目标周围没有缓冲带。这是不新增手柄换来的。
- 实现用 dnd-kit（core 6.3.1 / sortable 10.0.0 / utilities 3.2.2 / modifiers 9.0.0）。

## 实现位置

- `frontend/src/tools/bf-subscriptions/`：拖动交互、接口封装
- `internal/repo/subscriptions/store.go`：顺序持久化
- `api/subscriptions.go`：排序端点
