// SPDX-License-Identifier: GPL-3.0-or-later
// Loaded alongside CameraZoom only in the system Camera on the O3 Duo.
// Examine layer geometry after camera events on the main queue. Never touch
// capture outputs, recording orientation, mirroring or the UI's own layout.
#include "DuoRuntime.h"
#include "DuoCameraPolicy.h"

typedef struct { double x, y, w, h; } Rect;
typedef unsigned long long DispatchTime;
extern char _dispatch_main_q;
extern DispatchTime dispatch_time(DispatchTime, long long);
extern void dispatch_after_f(DispatchTime, void *, void *, void (*)(void *));

static Action layout, start, commit;
static void (*rotate)(Obj, Obj, double);
static int queued, settling;

static int isKind(Obj obj, const char *type) {
  Obj cls = objc_lookUpClass(type);
  return cls && has(obj, "isKindOfClass:") && SEND(signed char, Obj)(obj, SEL("isKindOfClass:"), cls);
}

static int onlyRearCamera(Obj session) {
  Obj outputs = prop(session, "outputs");
  long outputCount = number(outputs, "count");
  if (outputCount < 1 || outputCount > 16) return 0;
  for (long i = 0; i < outputCount; ++i)
    if (flag(at(outputs, i), "isRecording") == 1) return 0;
  Obj inputs = prop(session, "inputs");
  long n = number(inputs, "count");
  if (n <= 0 || n > 6) return 0;
  int rear = 0;
  for (long i = 0; i < n; ++i) {
    Obj device = prop(at(inputs, i), "device");
    if (!device) continue;
    long pos = number(device, "position");
    if (pos == 0) continue;  // Optional microphone.
    if (pos != 1 || rear) return 0;
    rear = 1;
  }
  return rear;
}

typedef struct {
  Obj connection;
  int angle, remaining;
} MainPreview;

// Ignore hidden, thumbnail and transition layers. In an ambiguous scene
// wait for the next layout instead of changing an arbitrary connection.
static int findLayer(Obj layer, int depth, MainPreview *p) {
  if (!layer || depth > 24 || --p->remaining < 0) return 0;
  if (flag(layer, "isHidden") == 1 || (has(layer, "opacity") && SEND(float)(layer, SEL("opacity")) <= 0)) return 1;
  if (isKind(layer, "AVCaptureVideoPreviewLayer")) {
    Obj session = prop(layer, "session"), connection = prop(layer, "connection");
    Rect bounds = has(layer, "bounds") ? SEND(Rect)(layer, SEL("bounds")) : (Rect){0};
    int angle = duoRearAngle(bounds.w, bounds.h);
    if (angle && flag(layer, "isPreviewing") == 1 && flag(session, "isRunning") == 1 &&
        flag(session, "isInterrupted") == 0 && flag(connection, "isActive") == 1 &&
        flag(connection, "isEnabled") == 1) {
      if (p->connection || !onlyRearCamera(session)) return 0;
      p->connection = connection;
      p->angle = angle;
    }
    return 1;
  }
  Obj sub = prop(layer, "sublayers");
  long count = sub ? number(sub, "count") : 0;
  if (count < 0 || count > p->remaining) return 0;
  for (long i = 0; i < count; ++i)
    if (!findLayer(at(sub, i), depth + 1, p)) return 0;
  return 1;
}

static int findWindow(Obj windows, MainPreview *p) {
  long n = number(windows, "count");
  if (n < 0 || n > 16) return 0;
  for (long i = 0; i < n; ++i) {
    Obj window = at(windows, i);
    if (flag(window, "isHidden") != 0) continue;
    Obj scene = prop(window, "windowScene");
    if (scene && number(scene, "activationState") != 0) continue;
    if (!findLayer(prop(window, "layer"), 0, p)) return 0;
  }
  return 1;
}

static void adjust(void) {
  Obj app = prop(objc_lookUpClass("UIApplication"), "sharedApplication");
  if (number(app, "applicationState") != 0) return;
  Obj device = objc_lookUpClass("AVCaptureDevice");
  if (!has(device, "authorizationStatusForMediaType:") ||
      SEND(long, Obj)(device, SEL("authorizationStatusForMediaType:"), string("vide")) != 3) return;
  MainPreview p = {0, 0, 1024};
  Obj windows = prop(app, "windows");
  if (number(windows, "count") > 0) {
    if (!findWindow(windows, &p)) return;
  } else {
    Obj scenes = prop(prop(app, "connectedScenes"), "allObjects");
    long n = number(scenes, "count");
    if (n <= 0 || n > 8) return;
    for (long i = 0; i < n; ++i) {
      Obj scene = at(scenes, i);
      if (number(scene, "activationState") == 0 && !findWindow(prop(scene, "windows"), &p)) return;
    }
  }
  Obj c = p.connection;
  if (!c || !has(c, "videoRotationAngle") || !has(c, "isVideoRotationAngleSupported:") ||
      !has(c, "setVideoRotationAngle:")) return;
  double current = SEND(double)(c, SEL("videoRotationAngle"));
  if (current >= 0 && current < 360 && current != p.angle &&
      SEND(signed char, double)(c, SEL("isVideoRotationAngleSupported:"), (double)p.angle))
    SEND(void, double)(c, SEL("setVideoRotationAngle:"), (double)p.angle);
}

static void apply(void *slot) {
  Obj pool = objc_autoreleasePoolPush();
  adjust();
  objc_autoreleasePoolPop(pool);
  __atomic_store_n((int *)slot, 0, __ATOMIC_RELEASE);
}

// Coalesce rapid layout changes. The session can start before its first
// preview, so take one trailing look after start or reconfiguration. Both
// callbacks rediscover the current connection; none retains a former lens.
static void changed(void) {
  if (!__atomic_exchange_n(&queued, 1, __ATOMIC_ACQ_REL))
    dispatch_after_f(dispatch_time(0, 110000000LL), &_dispatch_main_q, &queued, apply);
}
static void sessionChanged(void) {
  changed();
  if (!__atomic_exchange_n(&settling, 1, __ATOMIC_ACQ_REL))
    dispatch_after_f(dispatch_time(0, 650000000LL), &_dispatch_main_q, &settling, apply);
}

static void didLayout(Obj self, Obj cmd) { layout(self, cmd); changed(); }
static void didStart(Obj self, Obj cmd) { start(self, cmd); sessionChanged(); }
static void didCommit(Obj self, Obj cmd) { commit(self, cmd); sessionChanged(); }
static void didRotate(Obj self, Obj cmd, double value) {
  rotate(self, cmd, value);
  changed();
}

static void observe(Obj cls, const char *name, Action fn, Action *original) {
  Obj cmd = SEL(name), m = method(cls, cmd, "v16@0:8");
  if (!m) return;
  *original = method_getImplementation(m);
  class_replaceMethod(cls, cmd, fn, method_getTypeEncoding(m));
}

__attribute__((constructor)) static void install(void) {
  Obj pool = objc_autoreleasePoolPush();
  if (duoProfile()) {
    Obj session = objc_lookUpClass("AVCaptureSession");
    observe(objc_lookUpClass("AVCaptureVideoPreviewLayer"), "layoutSublayers", didLayout, &layout);
    observe(session, "startRunning", didStart, &start);
    observe(session, "commitConfiguration", didCommit, &commit);
    Obj cls = objc_lookUpClass("AVCaptureConnection"), cmd = SEL("setVideoRotationAngle:");
    Obj m = method(cls, cmd, "v24@0:8d16");
    if (m) {
      rotate = (void (*)(Obj, Obj, double))(void *)method_getImplementation(m);
      class_replaceMethod(cls, cmd, (Action)(void *)didRotate, method_getTypeEncoding(m));
    }
  }
  objc_autoreleasePoolPop(pool);
}
