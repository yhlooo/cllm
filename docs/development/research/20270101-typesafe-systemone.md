# TypeSafe System One 的调用语义

依据用户提供的 [OpenAPI 0.2.0 节选](../reference/typesafe-systemone.md)，以下结论针对 `POST /v1/systemone`。未对线上服务做实测。

## 一次请求的边界

一份字符串、对象或数组形式的 `state` 供一组具名问题共同使用。数组也代表一份内容。一次请求可混合题型，成功体为一个 JSON 对象，含实际模型名、按题名索引的答案和整次用量。题名和题型可以用来核对响应，JSON 对象的排列顺序没有关联意义。接口定义没有流式事件、历史消息或工具执行步骤。[请求](../reference/typesafe-systemone.md#systemonerequest) · [响应](../reference/typesafe-systemone.md#systemoneresponse)

## 题型和传输约束

- noul 返回概率。choice 的标准为 1–255 项的对象，所选项、置信度和概率分布分别返回。score 的标准为 1–10 档有序数组，从 0 编号，期望分可以是小数。box 返回归一化边界，置信度允许为空。[题型](../reference/typesafe-systemone.md#question) · [答案](../reference/typesafe-systemone.md#systemoneresponse)
- 模型可以放在请求体或查询串，两处同时出现时必须完全一致。图片和长上下文分别用专用请求头开启。图片占位符可出现在内容、指令和标准中。multipart 的首段为 request，其余图片分段与资产逐一对应。[请求参数](../reference/typesafe-systemone.md#post-v1systemone) · [图片](../reference/typesafe-systemone.md#multipartform-data)
- 400 的 detail 是字符串或对象，422 的 detail 是包含字段路径和说明的错误列表。协议层需要按状态码区分这两种结构。[400](../reference/typesafe-systemone.md#httpbadrequesterror) · [422](../reference/typesafe-systemone.md#httpvalidationerror)
