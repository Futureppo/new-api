# Tavily 渠道

Tavily 渠道（类型 `80`）支持搜索、正文提取、站点地图和站点抓取。每个模型都有原生接口，也可以通过 OpenAI Chat Completions 调用。

## 渠道配置

1. 在「渠道管理」中新增 Tavily 渠道，填入 Tavily API Key。默认地址为 `https://api.tavily.com`，可改为代理地址。多密钥模式沿用渠道的轮询或随机策略。
2. 点击「获取模型」加载四个预设模型，选择要启用的模型和分组。获取及同步预设列表不消耗 credits。
3. 通过「模型测试」验证密钥。默认搜索测试采用 `basic` 深度，最多返回一条结果。选择具体接口时使用与模型匹配的原生端点，也可以选 OpenAI 测试聊天转换。测试会消耗上游 credits。
4. 在「分组与模型定价设置」中配置每个模型的美元单价。自定义模型名通过模型映射指向下表中的模型，并按对外模型名配置每 credit 的单价。

| 模型 | 原生接口 | 原生输入 | 聊天输入及输出 |
| --- | --- | --- | --- |
| `tavily-search` | `POST /v1/search` | `query` | 关键词或问题，返回带标题、链接、摘要的编号列表 |
| `tavily-extract` | `POST /v1/extract` | `urls` 字符串或数组 | 每行一个网址，最多 20 个，返回正文和失败项 |
| `tavily-map` | `POST /v1/map` | `url` | 单个起始网址，返回站点链接列表 |
| `tavily-crawl` | `POST /v1/crawl` | `url` | 单个起始网址，按链接返回抓取的正文 |

## 原生接口

客户端使用 **new-api 令牌**。支持自定义 Base URL 的 Tavily 客户端可将地址设为 `https://你的站点/v1`。网关使用渠道密钥访问 Tavily。

```bash
export NEW_API_BASE_URL="https://your-gateway.example"
export NEW_API_TOKEN="sk-..."
curl "$NEW_API_BASE_URL/v1/search" \
  -H "Authorization: Bearer $NEW_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"query":"Tavily API","search_depth":"advanced","max_results":5,"include_usage":true}'
```

`/v1/search` 优先按请求中的 `model` 路由。省略模型时，含 `query` 的请求使用 `tavily-search`，原有 `prompt` 请求使用 OpenAI-local 的 `gpt-search`。另外三个接口默认选用上表对应的模型。模型映射后的操作须与接口路径一致。

```bash
curl "$NEW_API_BASE_URL/v1/extract" \
  -H "Authorization: Bearer $NEW_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"urls":["https://docs.tavily.com","https://example.com"],"extract_depth":"basic"}'

curl "$NEW_API_BASE_URL/v1/map" \
  -H "Authorization: Bearer $NEW_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"url":"https://docs.tavily.com","limit":10}'

curl "$NEW_API_BASE_URL/v1/crawl" \
  -H "Authorization: Bearer $NEW_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"url":"https://docs.tavily.com","limit":5,"instructions":"Find API reference pages"}'
```

原生接口同步返回 Tavily JSON。可直接传递 `include_answer`、`include_raw_content`、`include_domains` 等官方参数。设置 `include_usage: true` 可在响应的 `usage.credits` 中查看实际消耗。

## OpenAI SDK

使用最后一条用户消息作为查询词或网址。将高级参数放在顶层 `tavily` 对象中，OpenAI Python SDK 通过 `extra_body` 传入。

```python
import os
from openai import OpenAI

client = OpenAI(
    api_key=os.environ["NEW_API_TOKEN"],
    base_url=os.environ["NEW_API_BASE_URL"].rstrip("/") + "/v1",
)

result = client.chat.completions.create(
    model="tavily-search",
    messages=[{"role": "user", "content": "最近有哪些开源大模型发布？"}],
    extra_body={"tavily": {"search_depth": "advanced", "max_results": 5}},
)
print(result.choices[0].message.content)

stream = client.chat.completions.create(
    model="tavily-extract",
    messages=[{"role": "user", "content": "https://example.com\nhttps://docs.tavily.com"}],
    stream=True,
    stream_options={"include_usage": True},
)
for chunk in stream:
    if chunk.choices:
        print(chunk.choices[0].delta.content or "", end="")
    elif chunk.usage:
        print(chunk.usage.model_dump().get("credits"))
```

流式返回在 Tavily 完成请求后开始。网关按 OpenAI SSE 格式发送结果和结束标记。启用 `stream_options.include_usage` 时，最后一个数据块包含 credits。四个接口均不产生计费 token。

## 计费与验证

默认价为每 credit 0.008 美元。预扣按参数覆盖后的搜索深度、提取网址数或页面上限估算。最终费用为 `usage.credits × 模型单价 × 分组倍率`。上游明确返回零用量时退回全部预扣，缺少有效用量时返回 502 并退款。模型测试、消费日志均显示实际 credits。

常规测试使用本地模拟上游。真实联调需在环境中设置 `TAVILY_LIVE_TEST=1` 与 `TAVILY_API_KEY`，执行 `go test ./controller -run '^TestTavilyLiveGateway$' -count=1`。该测试发起一次基础搜索，预计消耗 1 credit。

[搜索](https://docs.tavily.com/documentation/api-reference/endpoint/search) · [正文提取](https://docs.tavily.com/documentation/api-reference/endpoint/extract) · [站点地图](https://docs.tavily.com/documentation/api-reference/endpoint/map) · [抓取](https://docs.tavily.com/documentation/api-reference/endpoint/crawl) · [官方计费](https://docs.tavily.com/documentation/api-credits)
