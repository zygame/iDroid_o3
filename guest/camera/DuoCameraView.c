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
extern const char *class_getName(Obj);
extern Obj objc_getAssociatedObject(Obj, const void *);
extern void objc_setAssociatedObject(Obj, const void *, Obj, Count);

static Action layout, start, commit;
static void (*rotate)(Obj, Obj, double);
static int queued, settling, late;
static char frontAngleKey, frontFitKey;

static int isKind(Obj obj, const char *type) {
  Obj cls = objc_lookUpClass(type);
  return cls && has(obj, "isKindOfClass:") && SEND(signed char, Obj)(obj, SEL("isKindOfClass:"), cls);
}

static int cameraPosition(Obj session) {
  Obj outputs = prop(session, "outputs");
  long outputCount = number(outputs, "count");
  if (outputCount < 1 || outputCount > 16) return 0;
  for (long i = 0; i < outputCount; ++i)
    if (flag(at(outputs, i), "isRecording") == 1) return 0;
  Obj inputs = prop(session, "inputs");
  long n = number(inputs, "count");
  if (n <= 0 || n > 6) return 0;
  int position = 0;
  for (long i = 0; i < n; ++i) {
    Obj device = prop(at(inputs, i), "device");
    if (!device) continue;
    long pos = number(device, "position");
    if (pos == 0) continue;  // Optional microphone.
    if ((pos != 1 && pos != 2) || position) return 0;
    position = (int)pos;
  }
  return position;
}

typedef struct {
  Obj connection, layer;
  Rect bounds;
  int angle, remaining, position;
} MainPreview;

typedef struct { double x, y; } Point;

// On V68 the slot carries a 1864 x 1398 frame even when AVFoundation
// calculates its scale for a larger stitched image. Read the actual scale
// after rotation. The controls are outside this clipped preview layer.
static double frontZoom(const MainPreview *p) {
  if (p->position != 2 || flag(p->layer, "masksToBounds") != 1) return 1;
  Obj sub = prop(p->layer, "sublayers"), slot = 0;
  long n = number(sub, "count");
  if (n < 1 || n > 16) return 1;
  for (long i = 0; i < n; ++i) {
    Obj child = at(sub, i), contents = prop(child, "contents");
    if (!contents) continue;  // gradient overlays
    if (slot || strcmp(class_getName(object_getClass(contents)), "CASlotProxy")) return 1;
    slot = child;
  }
  if (!slot || !has(slot, "affineTransform") || !has(slot, "position") || !has(slot, "bounds") ||
      !equal(prop(slot, "contentsGravity"), string("center"))) return 1;
  Point center = SEND(Point)(slot, SEL("position"));
  Rect bounds = SEND(Rect)(slot, SEL("bounds"));
  if (!(bounds.w == 0 && bounds.h == 0 &&
        duoMagnitude(center.x - p->bounds.x - p->bounds.w / 2) < 1 &&
        duoMagnitude(center.y - p->bounds.y - p->bounds.h / 2) < 1)) return 1;
  return duoPreviewZoom(p->bounds.w, p->bounds.h, SEND(DuoAffine)(slot, SEL("affineTransform")));
}

// The slot's affineTransform is rewritten by Camera. Apply the ratio to
// its parent instead. Never multiply a previous fit or overwrite a native
// nonidentity transform on a reused layer.
static void fitPreview(const MainPreview *p) {
  Obj layer = p->layer;
  Obj data = objc_getAssociatedObject(layer, &frontFitKey);
  if (!data && p->position != 2) return;
  if (!has(layer, "sublayerTransform") || !has(layer, "setSublayerTransform:")) return;
  double *installed = prop(data, "mutableBytes");
  DuoLayerMatrix current = SEND(DuoLayerMatrix)(layer, SEL("sublayerTransform"));
  int ours = installed && duoIsZoom(current, *installed);
  if (!ours && !duoIsZoom(current, 1)) {
    if (data) objc_setAssociatedObject(layer, &frontFitKey, 0, 1);
    return;
  }
  double scale = frontZoom(p);
  if (scale > 1) {
    if (!installed) {
      data = SEND(Obj, Count)(objc_lookUpClass("NSMutableData"), SEL("dataWithLength:"), sizeof(double));
      installed = prop(data, "mutableBytes");
      if (!installed) return;
      objc_setAssociatedObject(layer, &frontFitKey, data, 1);
    }
    *installed = scale;
  } else if (data) {
    objc_setAssociatedObject(layer, &frontFitKey, 0, 1);
  }
  if (duoIsZoom(current, scale)) return;
  Obj transaction = objc_lookUpClass("CATransaction");
  SEND(void)(transaction, SEL("begin"));
  SEND(void, signed char)(transaction, SEL("setDisableActions:"), 1);
  SEND(void, DuoLayerMatrix)(layer, SEL("setSublayerTransform:"), duoZoom(scale));
  SEND(void)(transaction, SEL("commit"));
}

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
      if (p->connection) return 0;
      p->position = cameraPosition(session);
      p->connection = connection;
      p->layer = layer;
      p->bounds = bounds;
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
  MainPreview p = {.remaining = 1024};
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
  if (c) fitPreview(&p);
  if (!p.position) return;
  if (!c || !has(c, "videoRotationAngle") || !has(c, "isVideoRotationAngleSupported:") ||
      !has(c, "setVideoRotationAngle:")) return;
  double current = SEND(double)(c, SEL("videoRotationAngle"));
  Obj previous = objc_getAssociatedObject(c, &frontAngleKey);
  if (p.position == 2) {
    p.angle = duoFrontAngle(current, number(previous, "integerValue"));
    if (p.angle < 0) return;
  } else if (previous) {
    objc_setAssociatedObject(c, &frontAngleKey, 0, 1);
  }
  if (!(current >= 0 && current < 360) || current == p.angle ||
      !SEND(signed char, double)(c, SEL("isVideoRotationAngleSupported:"), (double)p.angle)) return;
  if (p.position == 2) {
    // Keep only the applied angle on this preview connection. No session,
    // pixel buffer, mirror setting or capture output is retained or changed.
    Obj target = SEND(Obj, long)(objc_lookUpClass("NSNumber"), SEL("numberWithInteger:"), (long)p.angle);
    if (!target) return;
    objc_setAssociatedObject(c, &frontAngleKey, target, 1);  // OBJC_ASSOCIATION_RETAIN_NONATOMIC
  }
  SEND(void, double)(c, SEL("setVideoRotationAngle:"), (double)p.angle);
}

static void apply(void *slot) {
  Obj pool = objc_autoreleasePoolPush();
  // A rotation during adjust() can schedule one check of the new slot axes.
  __atomic_store_n((int *)slot, 0, __ATOMIC_RELEASE);
  adjust();
  objc_autoreleasePoolPop(pool);
}

// Coalesce rapid layout changes. The session can start before its first
// preview, so take two trailing looks after start or reconfiguration. All
// callbacks rediscover the current connection; none retains a former lens.
static void changed(void) {
  if (!__atomic_exchange_n(&queued, 1, __ATOMIC_ACQ_REL))
    dispatch_after_f(dispatch_time(0, 110000000LL), &_dispatch_main_q, &queued, apply);
}
static void sessionChanged(void) {
  changed();
  if (!__atomic_exchange_n(&settling, 1, __ATOMIC_ACQ_REL))
    dispatch_after_f(dispatch_time(0, 650000000LL), &_dispatch_main_q, &settling, apply);
  if (!__atomic_exchange_n(&late, 1, __ATOMIC_ACQ_REL))
    dispatch_after_f(dispatch_time(0, 1600000000LL), &_dispatch_main_q, &late, apply);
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
