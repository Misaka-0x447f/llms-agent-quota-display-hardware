#pragma once

#include <cJSON.h>

#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>

// 设备到 Windows CLI 服务器的纯解析逻辑：URL 端点与 /warmup 响应。
// 不含网络代码，固件和电脑端原生测试共用。
namespace cli_server {

constexpr size_t kMaxHostLength = 63;

struct Endpoint {
  char host[kMaxHostLength + 1] = {};
  // 服务器默认监听 8787；URL 省略端口时按 8787，写 :80 仍可覆盖。
  uint16_t port = 8787;
};

// 主机最后一段是 URL 标准认定的数字（十进制/0x 十六进制/前导 0 的八进制语义）时，
// 只接受标准四段十进制 IPv4（没有前导零、每段 0..255），例如 `127.1`、`0x7f000001`
// 这种会被 CLI 规范化的简写设备不接受。普通域名（如 box1）不在此列。
inline bool hostLabelIsNumber(const char* label, size_t length) {
  if (length == 0) return false;
  if (length >= 2 && label[0] == '0' && (label[1] == 'x' || label[1] == 'X')) {
    // "0x"/"0X" 本身也按 WHATWG 视为数字主机（规范化为 0.0.0.0），不能当域名。
    for (size_t i = 2; i < length; ++i) {
      const char c = label[i];
      const bool hex = (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') ||
                       (c >= 'A' && c <= 'F');
      if (!hex) return false;
    }
    return true;
  }
  for (size_t i = 0; i < length; ++i) {
    if (label[i] < '0' || label[i] > '9') return false;
  }
  return true;
}

inline bool hostEndsInNumber(const char* host) {
  // CLI 的 new URL 也会去掉末尾点；"127.0.0.1." 不是规范表示，应按数字主机处理。
  size_t length = std::strlen(host);
  while (length > 0 && host[length - 1] == '.') --length;
  const char* lastDot = nullptr;
  for (size_t i = 0; i < length; ++i) {
    if (host[i] == '.') lastDot = host + i;
  }
  const char* last = lastDot == nullptr ? host : lastDot + 1;
  return hostLabelIsNumber(last, static_cast<size_t>(host + length - last));
}

inline bool isCanonicalIpv4(const char* host) {
  int parts = 0;
  const char* p = host;
  for (;;) {
    const char* start = p;
    int value = 0;
    while (*p >= '0' && *p <= '9') {
      value = value * 10 + (*p - '0');
      if (value > 255) return false;
      ++p;
    }
    const size_t digits = static_cast<size_t>(p - start);
    if (digits == 0 || value > 255) return false;
    if (digits > 1 && start[0] == '0') return false;
    ++parts;
    if (*p == '\0') break;
    if (*p != '.') return false;
    ++p;
    if (*p == '\0') return false;
  }
  return parts == 4;
}

// 只接受 `http://host[:port][/]`（scheme 大小写不敏感，最多一个末尾 /），不接受
// 路径、查询、fragment、userinfo 和 IPv6。与 CLI 侧的校验保持同一口径；空 URL
// 表示未配置，不在这里处理。
inline bool parseUrl(const char* url, size_t length, Endpoint& out) {
  if (url == nullptr || length == 0) return false;
  if (length > 0 && url[length - 1] == '/') --length;
  static const char prefix[] = "http://";
  const size_t prefixLength = sizeof(prefix) - 1;
  if (length <= prefixLength) return false;
  for (size_t i = 0; i < prefixLength; ++i) {
    char c = url[i];
    if (c >= 'A' && c <= 'Z') c = static_cast<char>(c - 'A' + 'a');
    if (c != prefix[i]) return false;
  }
  const char* rest = url + prefixLength;
  const size_t restLength = length - prefixLength;
  if (std::memchr(rest, '/', restLength) != nullptr ||
      std::memchr(rest, '?', restLength) != nullptr ||
      std::memchr(rest, '#', restLength) != nullptr ||
      std::memchr(rest, '@', restLength) != nullptr) {
    return false;
  }
  const char* colon = static_cast<const char*>(std::memchr(rest, ':', restLength));
  const size_t hostLength = colon == nullptr ? restLength : static_cast<size_t>(colon - rest);
  if (hostLength == 0 || hostLength > kMaxHostLength) return false;
  if (colon != nullptr &&
      std::memchr(colon + 1, ':', restLength - hostLength - 1) != nullptr) {
    return false;  // 不解析 IPv6
  }
  Endpoint candidate;
  for (size_t i = 0; i < hostLength; ++i) {
    const unsigned char c = static_cast<unsigned char>(rest[i]);
    // 与 CLI 的共同主机字符集：ASCII 字母/数字/`.`/`-`/`_`。IDN 由 CLI 先转
    // punycode；`[box]`、`ho!st` 这类 new URL 会拒绝/编码的输入设备也拒绝。
    const bool allowed = (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') ||
                         (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '_';
    if (!allowed) return false;
    candidate.host[i] = static_cast<char>(c);
  }
  if (hostEndsInNumber(candidate.host) && !isCanonicalIpv4(candidate.host)) return false;
  candidate.host[hostLength] = '\0';
  if (colon != nullptr) {
    const char* portText = colon + 1;
    const size_t portLength = restLength - hostLength - 1;
    if (portLength == 0 || portLength > 5) return false;
    uint32_t port = 0;
    for (size_t i = 0; i < portLength; ++i) {
      if (portText[i] < '0' || portText[i] > '9') return false;
      port = port * 10 + static_cast<uint32_t>(portText[i] - '0');
    }
    if (port == 0 || port > 65535) return false;
    candidate.port = static_cast<uint16_t>(port);
  }
  out = candidate;
  return true;
}

// HTTP 响应帧。设备要求服务器显式发送 Content-Length；这里只解析响应头并检查
// 当前已收到的字节是否覆盖声明正文，不在正文里扫描头、也不依赖对端关闭连接。
struct HttpResponseHead {
  int statusCode = 0;
  int headerEnd = -1;
  int contentLength = -1;
  bool complete = false;
};

inline bool isHttpTokenChar(unsigned char c) {
  if ((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) return true;
  switch (c) {
    case '!': case '#': case '$': case '%': case '&': case '\'': case '*': case '+':
    case '-': case '.': case '^': case '_': case '`': case '|': case '~':
      return true;
    default:
      return false;
  }
}

inline bool isHttpFieldValueChar(unsigned char c) {
  return c == '\t' || (c >= 0x20 && c != 0x7f);
}

inline bool headerNameIs(const char* name, size_t length, const char* expected) {
  const size_t expectedLength = std::strlen(expected);
  if (length != expectedLength) return false;
  for (size_t i = 0; i < length; ++i) {
    char c = name[i];
    if (c >= 'A' && c <= 'Z') c = static_cast<char>(c - 'A' + 'a');
    if (c != expected[i]) return false;
  }
  return true;
}

// 两个已校验 URL 是否指向同一端点：默认 8787、显式 :80、末尾一个 /、scheme
// 大小写、主机 ASCII 大小写都视为等价。空 URL 只有两者都空时等价。
inline bool sameUrl(const char* first, size_t firstLength, const char* second,
                    size_t secondLength) {
  if (firstLength == 0 || secondLength == 0) return firstLength == 0 && secondLength == 0;
  Endpoint a;
  Endpoint b;
  if (!parseUrl(first, firstLength, a) || !parseUrl(second, secondLength, b)) {
    return firstLength == secondLength && std::strncmp(first, second, firstLength) == 0;
  }
  if (a.port != b.port) return false;
  const size_t aLength = std::strlen(a.host);
  const size_t bLength = std::strlen(b.host);
  if (aLength != bLength) return false;
  for (size_t i = 0; i < aLength; ++i) {
    unsigned char ca = static_cast<unsigned char>(a.host[i]);
    unsigned char cb = static_cast<unsigned char>(b.host[i]);
    if (ca >= 'A' && ca <= 'Z') ca = static_cast<unsigned char>(ca - 'A' + 'a');
    if (cb >= 'A' && cb <= 'Z') cb = static_cast<unsigned char>(cb - 'A' + 'a');
    if (ca != cb) return false;
  }
  return true;
}

// 解析 `HTTP/1.x NNN ...\r\n` 响应头；只接受明确、合法的 Content-Length（0..4096）。
inline bool parseHttpResponseHead(const char* data, size_t length, HttpResponseHead& out) {
  if (data == nullptr) return false;
  const char terminator[] = "\r\n\r\n";
  size_t headerEnd = 0;
  bool found = false;
  for (size_t i = 0; i + 4 <= length; ++i) {
    if (std::strncmp(data + i, terminator, 4) == 0) {
      headerEnd = i;
      found = true;
      break;
    }
  }
  if (!found) return false;
  // 头和状态行里出现 NUL 说明不是文本 HTTP 响应；正文里的 NUL 由 JSON 解析器拒绝。
  if (std::memchr(data, '\0', headerEnd + 4) != nullptr) return false;
  const char* statusLineEnd =
      static_cast<const char*>(std::memchr(data, '\n', headerEnd));
  if (statusLineEnd == nullptr || statusLineEnd <= data || statusLineEnd[-1] != '\r') return false;
  for (const char* q = data; q < statusLineEnd - 1; ++q) {
    const unsigned char c = static_cast<unsigned char>(*q);
    if ((c < 0x20 && c != '\t') || c == 0x7f) return false;
  }
  // 只接受 HTTP/1.0 和 HTTP/1.1；状态行必须是 "HTTP/1.x NNN SP/NUL reason \r\n"。
  if (std::strncmp(data, "HTTP/1.0 ", 9) != 0 && std::strncmp(data, "HTTP/1.1 ", 9) != 0) {
    return false;
  }
  const char* code = data + 9;
  if (code + 4 > statusLineEnd || code[0] < '0' || code[0] > '9' ||
      code[1] < '0' || code[1] > '9' || code[2] < '0' || code[2] > '9' ||
      code[3] != ' ') {
    return false;
  }
  const int status = (code[0] - '0') * 100 + (code[1] - '0') * 10 + (code[2] - '0');
  if (status < 100 || status > 599) return false;
  int contentLength = -1;
  bool hasTransferEncoding = false;
  const char* p = statusLineEnd + 1;
  // headerEnd 指向末尾 CRLF CRLF 的第一个 CR；最后一行头的 LF 在 headerEnd+1，
  // 搜索上限要包含最后的 CRLF，否则会漏掉最后一行的换行。
  const char* headerLimit = data + headerEnd + 2;
  while (p < headerLimit) {
    const char* lineEnd =
        static_cast<const char*>(std::memchr(p, '\n', static_cast<size_t>(headerLimit - p)));
    if (lineEnd == nullptr || lineEnd == p || lineEnd[-1] != '\r') return false;
    const char* endLine = lineEnd - 1;
    const char* colon =
        static_cast<const char*>(std::memchr(p, ':', static_cast<size_t>(endLine - p)));
    if (colon == nullptr || colon == p) return false;
    // 字段名必须是 HTTP token；"Transfer-Encoding : chunked"、空字段名等非法行
    // 不能被当成未知字段跳过。字段值也不允许除 HTAB 外的控制字节。
    const char* nameStart = p;
    const char* nameEnd = colon;
    for (const char* q = nameStart; q < nameEnd; ++q) {
      if (!isHttpTokenChar(static_cast<unsigned char>(*q))) return false;
    }
    for (const char* q = colon + 1; q < endLine; ++q) {
      if (!isHttpFieldValueChar(static_cast<unsigned char>(*q))) return false;
    }
    if (headerNameIs(nameStart, static_cast<size_t>(nameEnd - nameStart), "content-length")) {
      const char* value = colon + 1;
      const char* valueEnd = endLine;
      while (value < valueEnd && (*value == ' ' || *value == '\t')) ++value;
      while (valueEnd > value && (valueEnd[-1] == ' ' || valueEnd[-1] == '\t')) --valueEnd;
      if (value == valueEnd) return false;
      int parsed = 0;
      for (const char* q = value; q < valueEnd; ++q) {
        if (*q < '0' || *q > '9') return false;
        parsed = parsed * 10 + (*q - '0');
        if (parsed > 4096) return false;
      }
      if (contentLength >= 0 && contentLength != parsed) return false;
      contentLength = parsed;
    } else if (headerNameIs(nameStart, static_cast<size_t>(nameEnd - nameStart),
                            "transfer-encoding")) {
      hasTransferEncoding = true;
    }
    p = lineEnd + 1;
  }
  // 本协议只接受显式 Content-Length；chunked/Transfer-Encoding 不能和长度并存。
  if (hasTransferEncoding) return false;
  if (contentLength < 0) return false;
  out.statusCode = status;
  out.headerEnd = static_cast<int>(headerEnd);
  out.contentLength = contentLength;
  out.complete = length >= headerEnd + 4 + static_cast<size_t>(contentLength);
  return true;
}

// /warmup 的响应：{"ok":true} 或
// {"ok":false,"error":"...","detail":"..."}。error 是短失败类别；detail 是脱敏后的
// 诊断明细，可选，设备优先显示它。返回 false 表示响应格式本身无法解读；ok=false
// 且返回 true 是服务器明确报失败。带 length 的版本按声明的正文范围解析，拒绝其中
// 的原始 NUL：不能把带非法尾部的短 JSON 当成完整成功。json 必须在 json[length]
// 处有 NUL 终止符。
inline bool parseWarmupResponse(const char* json, size_t length, bool& ok, char* error,
                                size_t size, char* detail, size_t detailSize) {
  if (error != nullptr && size > 0) error[0] = '\0';
  if (detail != nullptr && detailSize > 0) detail[0] = '\0';
  if (json == nullptr) return false;
  // JSON 的字符串内不能有未转义的 C0 控制字节；字符串外只允许 SP/HTAB/CR/LF。
  // cJSON 会把很多 <=0x20 的字节当空白，不能只靠它做这道边界。
  bool inString = false;
  bool escaped = false;
  for (size_t i = 0; i < length; ++i) {
    const unsigned char c = static_cast<unsigned char>(json[i]);
    if (c == 0) return false;
    if (inString) {
      if (escaped) {
        escaped = false;
        continue;
      }
      if (c == '\\') {
        escaped = true;
        continue;
      }
      if (c == '"') {
        inString = false;
        continue;
      }
      if (c < 0x20) return false;
    } else {
      if (c == '"') {
        inString = true;
        continue;
      }
      if (c < 0x20 && c != '\t' && c != '\r' && c != '\n') return false;
    }
  }
  if (inString || escaped) return false;
  cJSON* root = cJSON_ParseWithLengthOpts(json, length + 1, nullptr, true);
  if (root == nullptr) return false;
  if (!cJSON_IsObject(root)) {
    cJSON_Delete(root);
    return false;
  }
  const cJSON* okValue = cJSON_GetObjectItemCaseSensitive(root, "ok");
  if (!cJSON_IsBool(okValue)) {
    cJSON_Delete(root);
    return false;
  }
  ok = cJSON_IsTrue(okValue);
  if (!ok && error != nullptr && size > 0) {
    const cJSON* message = cJSON_GetObjectItemCaseSensitive(root, "error");
    if (cJSON_IsString(message) && message->valuestring != nullptr) {
      std::snprintf(error, size, "%s", message->valuestring);
    } else {
      std::snprintf(error, size, "%s", "初始化失败");
    }
  }
  if (!ok && detail != nullptr && detailSize > 0) {
    const cJSON* diagnostic = cJSON_GetObjectItemCaseSensitive(root, "detail");
    if (cJSON_IsString(diagnostic) && diagnostic->valuestring != nullptr) {
      std::snprintf(detail, detailSize, "%s", diagnostic->valuestring);
    }
  }
  cJSON_Delete(root);
  return true;
}

// 兼容旧的 5 参数调用；不需要 detail 时 detail 传 nullptr/0 即可。
inline bool parseWarmupResponse(const char* json, size_t length, bool& ok, char* error,
                                size_t size) {
  return parseWarmupResponse(json, length, ok, error, size, nullptr, 0);
}

// 兼容以 NUL 终止的调用；内部走同一套长度解析。
inline bool parseWarmupResponse(const char* json, bool& ok, char* error, size_t size) {
  return parseWarmupResponse(json, json == nullptr ? 0 : std::strlen(json), ok, error, size);
}

inline bool parseWarmupResponse(const char* json, bool& ok, char* error, size_t size,
                                char* detail, size_t detailSize) {
  return parseWarmupResponse(json, json == nullptr ? 0 : std::strlen(json), ok, error, size,
                             detail, detailSize);
}

}  // namespace cli_server
