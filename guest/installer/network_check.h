// SPDX-License-Identifier: GPL-3.0-or-later

#import <Foundation/Foundation.h>
#include <errno.h>
#include <fcntl.h>
#include <ifaddrs.h>
#include <net/if.h>
#include <netdb.h>
#include <netinet/in.h>
#include <poll.h>
#include <stdio.h>
#include <sys/socket.h>
#include <unistd.h>

// A fixed destination. Even a server redirect must not trigger a second request.
@interface IDroidNetworkCheck : NSObject <NSURLSessionTaskDelegate>
@end
@implementation IDroidNetworkCheck
- (void)URLSession:(NSURLSession *)session task:(NSURLSessionTask *)task
    willPerformHTTPRedirection:(NSHTTPURLResponse *)response newRequest:(NSURLRequest *)request
    completionHandler:(void (^)(NSURLRequest *))completionHandler {
  completionHandler(nil);
}
@end

// Same interfaces as tests/guest/network.c and dnslookup.c, without reporting any addresses.
static BOOL guestInterfaceUp(void) {
  struct ifaddrs *list = NULL;
  if (getifaddrs(&list)) return NO;
  BOOL up = NO;
  for (struct ifaddrs *i = list; i; i = i->ifa_next) {
    if (i->ifa_addr && i->ifa_addr->sa_family == AF_INET && (i->ifa_flags & IFF_UP) &&
        !strcmp(i->ifa_name, "en0") && ((struct sockaddr_in *)i->ifa_addr)->sin_addr.s_addr) up = YES;
  }
  freeifaddrs(list);
  return up;
}

// A TCP connection to the address libc gave, by number: the transport layer
// alone, with no name lookup and no TLS, so a failure here is not read as a
// DNS or certificate failure and the other way round. The errno, or 0.
static int tcpConnect(struct in_addr address) {
  int fd = socket(AF_INET, SOCK_STREAM, 0);
  if (fd < 0) return errno;
  int flags = fcntl(fd, F_GETFL);
  if (flags < 0 || fcntl(fd, F_SETFL, flags | O_NONBLOCK) < 0) {
    int error = errno;
    close(fd);
    return error;
  }
  struct sockaddr_in target = {.sin_len = sizeof target, .sin_family = AF_INET,
                               .sin_port = htons(443), .sin_addr = address};
  int error = 0;
  if (connect(fd, (struct sockaddr *)&target, sizeof target) < 0) {
    if (errno != EINPROGRESS) {
      error = errno;
    } else {
      struct pollfd ready = {.fd = fd, .events = POLLOUT};
      int waited = poll(&ready, 1, 2000);
      if (waited == 0) {
        error = ETIMEDOUT;
      } else if (waited < 0) {
        error = errno;
      } else {
        socklen_t length = sizeof error;
        if (getsockopt(fd, SOL_SOCKET, SO_ERROR, &error, &length) < 0) error = errno;
      }
    }
  }
  close(fd);
  return error;
}

static char httpsResult(NSURLResponse *response, NSError *error) {
  if ([error.domain isEqual:NSURLErrorDomain]) {
    if (error.code == NSURLErrorTimedOut) return 'T';
    if (error.code <= NSURLErrorSecureConnectionFailed && error.code >= NSURLErrorClientCertificateRequired)
      return 'S';
  }
  if (error || ![response isKindOfClass:NSHTTPURLResponse.class]) return '-';
  NSInteger status = ((NSHTTPURLResponse *)response).statusCode;
  return status >= 200 && status < 300 ? '+' : 'H';
}

// 每次检查只打开一次结果文件。即使 Android 超时后重试，迟到的写入也只会落到旧文件。
static void checkNetwork(void) {
  int fd = open("/dev/idroid-network-report", O_WRONLY | O_CLOEXEC);
  if (fd < 0) return;
  static dispatch_semaphore_t idle;
  static dispatch_once_t once;
  dispatch_once(&once, ^{ idle = dispatch_semaphore_create(1); });
  if (dispatch_semaphore_wait(idle, DISPATCH_TIME_NOW)) {
    write(fd, "B", 1);
    close(fd);
    return;
  }
  void (^finish)(char) = ^(char code) {
    write(fd, &code, 1);
    close(fd);
    dispatch_semaphore_signal(idle);
  };
  // Do not block the control FIFO or the IPA installer on the guest resolver.
  NSTimeInterval start = NSProcessInfo.processInfo.systemUptime;
  dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
    @autoreleasepool {
      BOOL up = guestInterfaceUp();
      write(fd, up ? "+" : "-", 1);
      struct addrinfo hints = {.ai_family = AF_INET, .ai_socktype = SOCK_STREAM}, *answer = NULL;
      int err = getaddrinfo("example.com.", NULL, &hints, &answer);
      BOOL found = !err && answer && answer->ai_addr && answer->ai_family == AF_INET &&
                   ((struct sockaddr_in *)answer->ai_addr)->sin_addr.s_addr;
      int addresses = 0;
      struct in_addr first = {0};
      for (struct addrinfo *i = answer; i; i = i->ai_next) {
        if (i->ai_family != AF_INET || !i->ai_addr) continue;
        if (!addresses) first = ((struct sockaddr_in *)i->ai_addr)->sin_addr;
        addresses++;
      }
      if (answer) freeaddrinfo(answer);
      // The four layers a shared log has to tell apart, said once with their
      // error codes: en0, libc's getaddrinfo (mDNSResponder and configd),
      // TCP to the address by number, and HTTPS through Network.framework,
      // whose NSURLError code separates its own name lookup (-1003) from
      // connecting (-1004) and from TLS (the -1200s). stderr is closed for
      // this daemon, so ikernel keeps the line in ikernel.log, which the log
      // archive collects; the three stage codes alone could not say which
      // layer an HTTPS failure was. No address and no user name is logged.
      NSTimeInterval tcpStart = NSProcessInfo.processInfo.systemUptime;
      int tcp = found ? tcpConnect(first) : -1;
      long tcpMs = (long)((NSProcessInfo.processInfo.systemUptime - tcpStart) * 1000);
      if (NSProcessInfo.processInfo.systemUptime - start >= 10) {
        fprintf(stderr, "idroid-network-check: en0=%d gai=%d addresses=%d tcp=%d tcp_ms=%ld "
                        "https=T url_error=0 http=0\n",
                up, err, addresses, tcp, tcpMs);
        finish('T');
        return;
      }
      // URLSession can resolve through Network.framework even when libc fails.
      // 'D' keeps HTTPS pending. Older helpers ended the report with '-' instead.
      write(fd, found ? "+" : "D", 1);
      NSURLSessionConfiguration *config = NSURLSessionConfiguration.ephemeralSessionConfiguration;
      config.HTTPCookieStorage = nil;
      config.HTTPShouldSetCookies = NO;
      config.URLCredentialStorage = nil;
      config.URLCache = nil;
      config.timeoutIntervalForRequest = 8;
      config.timeoutIntervalForResource = 10;
      NSURLSession *session = [NSURLSession sessionWithConfiguration:config delegate:[IDroidNetworkCheck new]
                                                       delegateQueue:nil];
      NSMutableURLRequest *req = [NSMutableURLRequest requestWithURL:[NSURL URLWithString:@"https://example.com/"]];
      req.HTTPMethod = @"HEAD";
      [req setValue:@"iDroid" forHTTPHeaderField:@"User-Agent"];
      [req setValue:@"*" forHTTPHeaderField:@"Accept-Language"];
      [[session dataTaskWithRequest:req completionHandler:^(NSData *data, NSURLResponse *response, NSError *error) {
        char result = httpsResult(response, error);
        NSInteger http = [response isKindOfClass:NSHTTPURLResponse.class]
                             ? ((NSHTTPURLResponse *)response).statusCode : 0;
        fprintf(stderr, "idroid-network-check: en0=%d gai=%d addresses=%d tcp=%d tcp_ms=%ld "
                        "https=%c url_error=%ld http=%ld\n",
                up, err, addresses, tcp, tcpMs, result,
                error ? (long)error.code : 0L, (long)http);
        finish(result);
      }] resume];
      [session finishTasksAndInvalidate];
    }
  });
}
