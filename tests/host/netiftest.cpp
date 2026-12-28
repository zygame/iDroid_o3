// SPDX-License-Identifier: GPL-3.0-or-later

// Synthetic route records; exercise the real production NET_RT_DUMP serializer.
#include <arpa/inet.h>
#include <initializer_list>
#include <cstdio>
#include <cstring>
#include <sys/socket.h>
#include <unistd.h>
#include "../../kernel/network_route.h"
#include "../../kernel/wifi.h"
#include "../../kernel/proc.h"
#include "../../kernel/trap.h"
namespace idroid::wifi {
CarPlayLink active;
bool is_enabled = false, is_associated = false;
CarPlayLink carplay_link() { return active; }
bool enabled() { return is_enabled; }
bool powered() { return is_enabled; }
bool associated() { return is_associated; }
bool control_plane() { return false; }
}
namespace idroid::proc { int32_t self_pid() { return 1; } Transfers& transfers() { static Transfers value{}; return value; } }
namespace idroid::path { const char* root() { return "/"; } size_t root_len() { return 1; } }
namespace idroid::trap {
static NetworkRoute fixture;
NetworkRoute network_route() { return fixture; }
uint32_t net_guest_ifindex_to_host(uint32_t) { return 0; }
uint32_t net_host_ifindex_to_guest(uint32_t) { return 0; }
bool net_loopback(const sockaddr_storage&) { return false; }
bool net_multipath(int) { return false; }
bool copy_in(void* dst, uint64_t src, size_t n) { memcpy(dst, reinterpret_cast<void*>(src), n); return true; }
bool copy_out(uint64_t dst, const void* src, size_t n) { memcpy(reinterpret_cast<void*>(dst), src, n); return true; }
Sys net_mib(const int*, unsigned, uint64_t, uint64_t);
bool net_ioctl(int fd, uint32_t cmd, uint64_t arg, Sys* out);
}
int main() {
  using namespace idroid::trap;
  const int name[] = {4,17,0,2,1,0};
  const int gw_name[] = {4,17,0,2,2,2};  // NET_RT_FLAGS with RTF_GATEWAY
  unsigned char bytes[512] = {};
  auto dump_mib = [&](const int* mib) {
    uint64_t size = sizeof bytes;
    memset(bytes, 0, sizeof bytes);
    auto result = net_mib(mib, 6, reinterpret_cast<uint64_t>(bytes), reinterpret_cast<uint64_t>(&size));
    return result.err ? UINT64_MAX : size;
  };
  auto dump = [&] { return dump_mib(name); };
  auto dump_gw = [&] { return dump_mib(gw_name); };
  auto check_gw = [&](uint64_t len, uint32_t expected_gw_be) {
    if (len != 140 || bytes[2] != 5 || bytes[3] != 4 || !(bytes[8] & 2) || bytes[109] != 2)
      return false;
    uint32_t got = 0;
    memcpy(&got, bytes + 112, 4);
    return got == expected_gw_be;
  };

  // Non-VPN non-default cellular route stays omitted from NET_RT_DUMP.
  fixture = {htonl(0x0a000002), htonl(0xffffff00), 0, 0x086c, true};
  if (!fixture.routed() || fixture.is_vpn() || dump() != 0 || dump_gw() != 0) {
    fprintf(stderr, "NET_RT_DUMP published nondefault omitted: FAILED\n"); return 1;
  }
  // Non-VPN direct default cellular route stays 144-byte AF_LINK without RTF_GATEWAY.
  fixture.flags = 0x086d;
  if (!fixture.routed() || dump() != 144 || bytes[2] != 5 || bytes[3] != 4 || (bytes[8] & 2) || dump_gw() != 0) return 2;

  // VPN direct full-default /30 emits a 140-byte RTF_GATEWAY peer route.
  fixture = {htonl(0xac130001u), htonl(0xfffffffcu), 0, 0x08a7, true};  // 172.19.0.1/30 -> 172.19.0.2
  if (!fixture.is_vpn() || !check_gw(dump(), htonl(0xac130002u)) ||
      !check_gw(dump_gw(), htonl(0xac130002u))) return 10;
  // VPN split-tunnel (0x08e4 and legacy 0x0864) still emits a 140-byte RTF_GATEWAY peer route.
  fixture = {htonl(0xc6120001u), htonl(0xffff0000u), 0, 0x08e4, true};  // 198.18.0.1/16 -> 198.18.0.2
  if (!fixture.is_vpn() || !check_gw(dump(), htonl(0xc6120002u)) ||
      !check_gw(dump_gw(), htonl(0xc6120002u))) return 11;
  fixture.flags = 0x0864;
  if (!fixture.is_vpn() || !check_gw(dump(), htonl(0xc6120002u)) ||
      !check_gw(dump_gw(), htonl(0xc6120002u))) return 12;
  // /24, /31, /32, and explicit non-zero VPN gateway.
  fixture = {htonl(0x0a000002u), htonl(0xffffff00u), 0, 0x08a7, true};
  if (!check_gw(dump(), htonl(0x0a000001u))) return 13;
  fixture = {htonl(0x0a010a01u), htonl(0xfffffffeu), 0, 0x08a7, true};
  if (!check_gw(dump(), htonl(0x0a010a00u))) return 14;
  fixture = {htonl(0x0a424202u), htonl(0xffffffffu), 0, 0x08a7, true};
  if (!check_gw(dump(), htonl(0x0a424202u))) return 15;
  fixture = {htonl(0x0a000002u), htonl(0xffffff00u), htonl(0x0a0000feu), 0x08a7, true};
  if (!check_gw(dump(), htonl(0x0a0000feu))) return 16;
  // Offline VPN emits no route.
  fixture = {0, htonl(0xffffff00u), 0, 0x08a7, true};
  if (fixture.routed() || dump() != 0 || dump_gw() != 0) return 3;

  // SIOCGIFFUNCTIONALTYPE on en0 reflects VPN underlying transport and Wi-Fi fallback.
  int sock = socket(AF_INET, SOCK_DGRAM, 0);
  if (sock < 0) return 17;
  auto en0_ftype = [&](uint32_t* ftype_out) {
    unsigned char ifr[32] = {};
    memcpy(ifr, "en0", 3);
    Sys out{};
    if (!net_ioctl(sock, 0xc02069adu, reinterpret_cast<uint64_t>(ifr), &out) || out.err) return false;
    memcpy(ftype_out, ifr + 16, 4);
    return true;
  };
  uint32_t ft = 99;
  fixture = {htonl(0x0a000002u), htonl(0xffffff00u), 0, 0x08a7, true};
  if (!en0_ftype(&ft) || ft != 3u) return 18;
  fixture.flags = 0x08ed;
  if (!en0_ftype(&ft) || ft != 5u) return 19;
  fixture.flags = 0x08a5;
  idroid::wifi::is_enabled = true;
  idroid::wifi::is_associated = false;
  if (!en0_ftype(&ft) || ft != 0u) return 20;
  idroid::wifi::is_associated = true;
  if (!en0_ftype(&ft) || ft != 3u) return 21;
  idroid::wifi::is_enabled = false;
  idroid::wifi::is_associated = false;
  close(sock);

  // CarPlay is an extra local address for the sender. Both copies of
  // getifaddrs see it, but NET_RT_DUMP and the default address stay intact.
  fixture = {0, htonl(0xffffff00u), 0, 0x086d, true};
  using idroid::wifi::active;
  active = {htonl(0xc0a80132), htonl(0xffffff00), htonl(0xc0a80116), 1};
  if (dump() != 0) return 4;
  fixture.addr = htonl(0x0a000002);
  if (dump() != 144) return 5;
  uint32_t addr, mask;
  if (!net_en0_ipv4(&addr, &mask) || addr != fixture.addr || mask != fixture.mask) return 6;
  for (int op : {3, 6}) {
    int list[] = {4, 17, 0, 2, op, 4};
    size_t first = (op == 3 ? 112 : 160) + 24;
    auto addresses = [&] {
      uint64_t size = sizeof bytes;
      auto r = net_mib(list, 6, reinterpret_cast<uint64_t>(bytes), reinterpret_cast<uint64_t>(&size));
      return r.err ? UINT64_MAX : size;
    };
    if (addresses() != first + 2 * 68 || memcmp(bytes + first + 40, &active.local, 4) ||
        memcmp(bytes + first + 24, &active.mask, 4) || memcmp(bytes + first + 108, &fixture.addr, 4)) return 7;
    uint32_t old = fixture.addr;
    fixture.addr = active.local;
    if (addresses() != first + 68) return 8;
    fixture.addr = old;
    active.mdns_responder = true;
    if (addresses() != first + 68 || memcmp(bytes + first + 40, &active.local, 4)) return 9;
    active.mdns_responder = false;
  }
  active = {};
  puts("route interface replay: default, VPN peer gateway and scoped addresses ok");
}
