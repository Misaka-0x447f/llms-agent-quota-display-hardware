#include <unity.h>
#include <string>

#include "../../src/cli_server.h"

void setUp() {}
void tearDown() {}

void valid_urls_parse_host_and_port() {
  cli_server::Endpoint endpoint;
  const char* ipUrl = "http://192.168.1.10:8787";
  TEST_ASSERT_TRUE(cli_server::parseUrl(ipUrl, strlen(ipUrl), endpoint));
  TEST_ASSERT_EQUAL_STRING("192.168.1.10", endpoint.host);
  TEST_ASSERT_EQUAL_UINT16(8787, endpoint.port);
  const char* hostUrl = "http://example.local";
  TEST_ASSERT_TRUE(cli_server::parseUrl(hostUrl, strlen(hostUrl), endpoint));
  TEST_ASSERT_EQUAL_STRING("example.local", endpoint.host);
  TEST_ASSERT_EQUAL_UINT16(8787, endpoint.port);
  const char* explicitPort80 = "http://example.local:80";
  TEST_ASSERT_TRUE(cli_server::parseUrl(explicitPort80, strlen(explicitPort80), endpoint));
  TEST_ASSERT_EQUAL_UINT16(80, endpoint.port);
  const char* fiveDigitPort = "http://example.local:00080";
  TEST_ASSERT_TRUE(cli_server::parseUrl(fiveDigitPort, strlen(fiveDigitPort), endpoint));
  TEST_ASSERT_EQUAL_UINT16(80, endpoint.port);
  const char* slashUrl = "http://example.local:8787/";
  TEST_ASSERT_TRUE(cli_server::parseUrl(slashUrl, strlen(slashUrl), endpoint));
  TEST_ASSERT_EQUAL_UINT16(8787, endpoint.port);
  const char* maxPortUrl = "http://example.local:65535";
  TEST_ASSERT_TRUE(cli_server::parseUrl(maxPortUrl, strlen(maxPortUrl), endpoint));
  TEST_ASSERT_EQUAL_UINT16(65535, endpoint.port);
  const char* canonicalIpv4 = "http://127.0.0.1";
  TEST_ASSERT_TRUE(cli_server::parseUrl(canonicalIpv4, strlen(canonicalIpv4), endpoint));
  TEST_ASSERT_EQUAL_STRING("127.0.0.1", endpoint.host);
  const char* domainWithDigit = "http://box1";
  TEST_ASSERT_TRUE(cli_server::parseUrl(domainWithDigit, strlen(domainWithDigit), endpoint));
  TEST_ASSERT_EQUAL_STRING("box1", endpoint.host);
  const char* upperUrl = "HTTP://Example.Local:8787/";
  TEST_ASSERT_TRUE(cli_server::parseUrl(upperUrl, strlen(upperUrl), endpoint));
  TEST_ASSERT_EQUAL_STRING("Example.Local", endpoint.host);
  TEST_ASSERT_EQUAL_UINT16(8787, endpoint.port);
}

void invalid_urls_are_rejected() {
  const char* invalid[] = {
      "", "https://example.local", "http://", "http:///path", "http://host/path",
      "http://host:0", "http://host:65536", "http://host:abc", "http://host:1:2",
      "http://user@host", "http://host?x", "http://host#x", "http://[::1]:8787",
      "http://host:123456", "http://127.1", "http://0x7f000001",
      "http://0177.0.0.1", "http://127.0.0.1.", "http://box.1",
      "http://127.0.0.256", "http://0x", "http://0X", "http://0x.",
      "http://0X.", "http://foo.0x", "http://0x..",
  };
  for (const char* value : invalid) {
    cli_server::Endpoint endpoint;
    TEST_ASSERT_FALSE(cli_server::parseUrl(value, strlen(value), endpoint));
  }
  std::string host63(63, 'a');
  std::string url63 = "http://" + host63;
  cli_server::Endpoint endpoint;
  TEST_ASSERT_TRUE(cli_server::parseUrl(url63.c_str(), url63.size(), endpoint));
  std::string host64(64, 'a');
  std::string url64 = "http://" + host64;
  TEST_ASSERT_FALSE(cli_server::parseUrl(url64.c_str(), url64.size(), endpoint));
}

// HTTP 响应头：精确匹配 Content-Length、忽略 X-Content-Length、正文不足时 complete=false。
void http_response_head_is_parsed_strictly() {
  const char* full =
      "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n"
      "Content-Length: 11\r\nConnection: close\r\n\r\n{\"ok\":true}";
  cli_server::HttpResponseHead head;
  TEST_ASSERT_TRUE(cli_server::parseHttpResponseHead(full, strlen(full), head));
  TEST_ASSERT_EQUAL_INT(200, head.statusCode);
  TEST_ASSERT_EQUAL_INT(11, head.contentLength);
  TEST_ASSERT_TRUE(head.complete);

  const char* prefixed =
      "HTTP/1.1 200 OK\r\nX-Content-Length: 99\r\ncontent-length: 11\r\n\r\n{\"ok\":true}";
  TEST_ASSERT_TRUE(cli_server::parseHttpResponseHead(prefixed, strlen(prefixed), head));
  TEST_ASSERT_EQUAL_INT(11, head.contentLength);
  TEST_ASSERT_TRUE(head.complete);

  const char* truncated =
      "HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n{\"ok\":true}";
  TEST_ASSERT_TRUE(cli_server::parseHttpResponseHead(truncated, strlen(truncated), head));
  TEST_ASSERT_EQUAL_INT(100, head.contentLength);
  TEST_ASSERT_FALSE(head.complete);

  const char* missing = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(missing, strlen(missing), head));
  const char* invalid =
      "HTTP/1.1 200 OK\r\nContent-Length: 12x\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(invalid, strlen(invalid), head));
  const char* duplicate =
      "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nContent-Length: 3\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(duplicate, strlen(duplicate), head));
  const char* sameDuplicate =
      "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_TRUE(cli_server::parseHttpResponseHead(sameDuplicate, strlen(sameDuplicate), head));
  const char* transfer =
      "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(transfer, strlen(transfer), head));
  const char* badVersion = "HTTP/2.0 200 OK\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(badVersion, strlen(badVersion), head));
  const char* badStatus = "HTTP/1.1 20 OK\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(badStatus, strlen(badStatus), head));
  const char* noSeparator = "HTTP/1.1 200\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(noSeparator, strlen(noSeparator), head));
  const char* emptyReason = "HTTP/1.1 200 \r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_TRUE(cli_server::parseHttpResponseHead(emptyReason, strlen(emptyReason), head));
  TEST_ASSERT_EQUAL_INT(200, head.statusCode);
  const char* fieldSpace = "HTTP/1.1 200 OK\r\nContent-Length : 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(fieldSpace, strlen(fieldSpace), head));
  const char* transferSpace =
      "HTTP/1.1 200 OK\r\nTransfer-Encoding : chunked\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(transferSpace, strlen(transferSpace), head));
  const char* bareLf =
      "HTTP/1.1 200 OK\r\nX-Test: a\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(bareLf, strlen(bareLf), head));
  const char* emptyName = "HTTP/1.1 200 OK\r\n: x\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(emptyName, strlen(emptyName), head));
  const char* controlValue =
      "HTTP/1.1 200 OK\r\nX-Test: a\x01" "b\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(controlValue, strlen(controlValue), head));
  const char withNulHeader[] =
      "HTTP/1.1 200 OK\r\nX-Test: a\0b\r\nContent-Length: 2\r\n\r\n{}";
  TEST_ASSERT_FALSE(cli_server::parseHttpResponseHead(withNulHeader, sizeof(withNulHeader) - 1, head));
}

// /warmup 响应：ok 必须存在且是 bool；error 是失败时的可选说明。
void warmup_response_is_parsed() {
  bool ok = false;
  char error[16] = {};
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(R"({"ok":true})", ok, error, sizeof(error)));
  TEST_ASSERT_TRUE(ok);
  // 声明正文里含原始 NUL：cJSON 的 NUL 边界不能把后面的非法尾部藏掉。
  const char withNul[] = "{\"ok\":true}\0junk";
  TEST_ASSERT_FALSE(cli_server::parseWarmupResponse(withNul, sizeof(withNul) - 1, ok, error,
                                                    sizeof(error)));
  TEST_ASSERT_EQUAL_STRING("", error);
  // 服务器响应体末尾带一个换行（Content-Length 把它算进去）；cJSON 必须接受尾随空白。
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse("{\"ok\":true}\n", ok, error, sizeof(error)));
  TEST_ASSERT_TRUE(ok);
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(
      R"({"ok":false,"error":"boom"})", ok, error, sizeof(error)));
  TEST_ASSERT_FALSE(ok);
  TEST_ASSERT_EQUAL_STRING("boom", error);
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(R"({"ok":false})", ok, error, sizeof(error)));
  TEST_ASSERT_FALSE(ok);
  TEST_ASSERT_EQUAL_STRING("初始化失败", error);
  // 错误文案超过缓冲区时必须截断且保证 NUL 结尾。
  char tiny[5] = {};
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(
      R"({"ok":false,"error":"0123456789"})", ok, tiny, sizeof(tiny)));
  TEST_ASSERT_EQUAL_STRING("0123", tiny);
}

void warmup_detail_is_parsed_independently() {
  bool ok = true;
  char error[16] = {};
  char detail[32] = {};
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(
      R"({"ok":false,"error":"codex failed","detail":"exit 1; stderr: bad token"})", ok,
      error, sizeof(error), detail, sizeof(detail)));
  TEST_ASSERT_FALSE(ok);
  TEST_ASSERT_EQUAL_STRING("codex failed", error);
  TEST_ASSERT_EQUAL_STRING("exit 1; stderr: bad token", detail);
  char smallDetail[8] = {};
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(
      R"({"ok":false,"error":"boom","detail":"0123456789"})", ok, error, sizeof(error),
      smallDetail, sizeof(smallDetail)));
  TEST_ASSERT_EQUAL_STRING("0123456", smallDetail);
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(
      R"({"ok":false,"error":"boom"})", ok, error, sizeof(error), detail, sizeof(detail)));
  TEST_ASSERT_EQUAL_STRING("boom", error);
  TEST_ASSERT_EQUAL_STRING("", detail);
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(
      R"({"ok":false,"error":"boom","detail":"reason"})", ok, error, sizeof(error),
      detail, sizeof(detail)));
  TEST_ASSERT_EQUAL_STRING("reason", detail);
}

void malformed_warmup_responses_are_rejected() {
  bool ok = true;
  char error[16] = {};
  const char* invalid[] = {"", "not json", R"({"error":"x"})", R"({"ok":1})",
                           R"({"ok":true,"error":"x"})"};
  // 最后一条是合法的 ok=true，不应被拒绝。
  for (size_t i = 0; i < 4; ++i) {
    TEST_ASSERT_FALSE(cli_server::parseWarmupResponse(invalid[i], ok, error, sizeof(error)));
  }
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(invalid[4], ok, error, sizeof(error)));
  TEST_ASSERT_TRUE(ok);
}

// 等价 URL 不应重置状态；端口/主机/空配置变化才算换端点。
void equivalent_cli_endpoints_compare_equal() {
  TEST_ASSERT_TRUE(cli_server::sameUrl("HTTP://Box/", 11, "http://box:8787", 15));
  TEST_ASSERT_FALSE(cli_server::sameUrl("http://box/", 11, "http://box:8788", 15));
  TEST_ASSERT_FALSE(cli_server::sameUrl("http://box", 10, "http://box2", 11));
  TEST_ASSERT_TRUE(cli_server::sameUrl("", 0, "", 0));
  TEST_ASSERT_FALSE(cli_server::sameUrl("", 0, "http://box", 10));
}

// 正文声明长度内的非法控制字节不能因 cJSON 的空白处理而被接受。
void warmup_response_rejects_raw_control_bytes() {
  bool ok = true;
  char error[64] = {};
  const char invalidAfter[] = "{\"ok\":true}\x01";
  TEST_ASSERT_FALSE(cli_server::parseWarmupResponse(invalidAfter, sizeof(invalidAfter) - 1, ok,
                                                    error, sizeof(error)));
  const char invalidInside[] = "{\"ok\":true,\"x\":\"a\x01b\"}";
  TEST_ASSERT_FALSE(cli_server::parseWarmupResponse(invalidInside, sizeof(invalidInside) - 1, ok,
                                                    error, sizeof(error)));
  const char trailingNewline[] = "{\"ok\":true}\n";
  TEST_ASSERT_TRUE(cli_server::parseWarmupResponse(trailingNewline, sizeof(trailingNewline) - 1,
                                                   ok, error, sizeof(error)));
  TEST_ASSERT_TRUE(ok);
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(valid_urls_parse_host_and_port);
  RUN_TEST(invalid_urls_are_rejected);
  RUN_TEST(http_response_head_is_parsed_strictly);
  RUN_TEST(warmup_response_is_parsed);
  RUN_TEST(warmup_detail_is_parsed_independently);
  RUN_TEST(malformed_warmup_responses_are_rejected);
  RUN_TEST(warmup_response_rejects_raw_control_bytes);
  RUN_TEST(equivalent_cli_endpoints_compare_equal);
  return UNITY_END();
}
