// SPDX-License-Identifier: GPL-3.0-or-later
// V68 / lhasa. The existing Camera2 provider owns permission, frame delivery
// and conversion. No capture is started here. Only a live, ordinary front
// preview with a silent stitcher can take the measured single-camera path.
#include "DuoRuntime.h"
#include "DuoCameraPolicy.h"

extern const char *class_getName(Obj);
extern Obj objc_retain(Obj);
extern Obj objc_getAssociatedObject(Obj, const void *);
extern void objc_setAssociatedObject(Obj, const void *, Obj, Count);
extern int objc_sync_enter(Obj);
extern int objc_sync_exit(Obj);
extern void *dlsym(void *, const char *);

static int namedNode(Obj node, const char *name) {
  return node && !strcmp(class_getName(object_getClass(node)), name);
}
#include "DuoPreviewRoute.h"

typedef struct { int w, h; } Dimensions;
typedef struct { long long value; int scale; unsigned flags; long long epoch; } MediaTime;
typedef void (*Render)(Obj, Obj, Obj, Obj);
typedef void (*Emit)(Obj, Obj, Obj);
static Render renderNative;
static Emit emitNative;
static Obj (*formatOf)(Obj), (*imageOf)(Obj);
static unsigned (*mediaOf)(Obj), (*subtypeOf)(Obj);
static Dimensions (*dimensionsOf)(Obj);
static MediaTime (*timeOf)(Obj);
static Obj (*copyAttachment)(Obj, Obj, void *);
static Obj (*getAttachment)(Obj, Obj, void *);
static void (*releaseCF)(Obj);
static Obj metadataKey, portKey, frontPort;
static char stateKey;

// provider.m attaches MetadataDictionary.PortType to its CVPixelBuffer.
// CMCapture can propagate the dictionary to the CMSampleBuffer. A graph
// index, the sample's dimensions or the previous lens cannot identify it.
static int frontPreview(Obj sample, double *seconds) {
  Obj format = formatOf(sample);
  if (!format || mediaOf(format) != 0x76696465 || subtypeOf(format) != 0x34323066) return 0; // vide / 420f
  Dimensions d = dimensionsOf(format);
  if (d.w != duoFrontWidth || d.h != duoFrontHeight) return 0;
  MediaTime time = timeOf(sample);
  if (!(time.flags & 1) || (time.flags & 28) || time.scale <= 0 || time.value < 0) return 0;
  *seconds = (double)time.value / time.scale;
  Obj image = imageOf(sample);
  if (!image) return 0;
  Obj metadata = copyAttachment(image, metadataKey, 0);
  Obj pixelPort = value(metadata, portKey);
  Obj samplePort = getAttachment ? value(getAttachment(sample, metadataKey, 0), portKey) : 0;
  int front = duoFrontPorts(pixelPort != 0, equal(pixelPort, frontPort),
                            samplePort != 0, equal(samplePort, frontPort));
  if (metadata) releaseCF(metadata);
  return front;
}

// One state per native preview output. No camera objects or samples are
// retained by the state. Serialize only the bookkeeping, never graph calls.
static Obj previewState(Obj output, int create) {
  Obj data = objc_getAssociatedObject(output, &stateKey);
  if (data || !create) return data;
  if (objc_sync_enter(output)) return 0;
  data = objc_getAssociatedObject(output, &stateKey);
  if (!data) {
    data = SEND(Obj, Count)(objc_lookUpClass("NSMutableData"), SEL("dataWithLength:"), sizeof(DuoPreviewState));
    if (data) objc_setAssociatedObject(output, &stateKey, data, 01401); // OBJC_ASSOCIATION_RETAIN
  }
  objc_sync_exit(output);
  return data;
}

static void emitted(Obj port, Obj cmd, Obj sample) {
  // Only the stitcher's own output ever has state. The terminal port
  // used for fallback must not be mistaken for native stitcher output.
  Obj data = sample ? objc_getAssociatedObject(port, &stateKey) : 0;
  if (data && !objc_sync_enter(data)) {
    DuoPreviewState *s = prop(data, "mutableBytes");
    if (s) s->emitted = 1;
    objc_sync_exit(data);
  }
  emitNative(port, cmd, sample);
}

static void render(Obj node, Obj cmd, Obj sample, Obj input) {
  Obj outputs = prop(node, "outputs");
  Obj root = number(outputs, "count") == 1 ? at(outputs, 0) : 0;
  if (!namedNode(root, "BWNodeOutput")) return renderNative(node, cmd, sample, input);
  Obj end = 0, first = 0;
  double seconds = -1;
  if (input && sample && flag(node, "trueVideoCaptureEnabled") == 0 &&
      flag(input, "isEnabled") == 1 && flag(input, "mediaTypeIsSecureVideo") == 0) {
    Obj inputs = prop(node, "inputs");
    if (number(inputs, "count") == 1 && at(inputs, 0) == input && frontPreview(sample, &seconds)) {
      end = duoPreviewEnd(node, &first);
      if (first != root) end = 0;
    }
  }
  Obj data = previewState(root, end != 0);
  int deliver = 0;
  if (data && !objc_sync_enter(data)) {
    DuoPreviewState *s = prop(data, "mutableBytes");
    if (s) deliver = duoTryPreview(s, input, end, seconds);
    objc_sync_exit(data);
  }
  if (deliver) SEND(void, Obj)(end, SEL("emitSampleBuffer:"), sample);
  else renderNative(node, cmd, sample, input);
}

static void installPreview(void) {
  Obj stitcher = objc_lookUpClass("BWPreviewStitcherNode"), output = objc_lookUpClass("BWNodeOutput");
  Obj draw = SEL("renderSampleBuffer:forInput:"), send = SEL("emitSampleBuffer:");
  Obj renderMethod = method(stitcher, draw, "v32@0:8^{opaqueCMSampleBuffer=}16@24");
  Obj emitMethod = method(output, send, "v24@0:8^{opaqueCMSampleBuffer=}16");
  if (!renderMethod || !emitMethod || !objc_lookUpClass("IDroidPreviewConverter") || !duoProfile()) return;
#define LOOKUP(fn, name) fn = (__typeof__(fn))dlsym((void *)-2, #name)
  LOOKUP(formatOf, CMSampleBufferGetFormatDescription);
  LOOKUP(imageOf, CMSampleBufferGetImageBuffer);
  LOOKUP(mediaOf, CMFormatDescriptionGetMediaType);
  LOOKUP(subtypeOf, CMFormatDescriptionGetMediaSubType);
  LOOKUP(dimensionsOf, CMVideoFormatDescriptionGetDimensions);
  LOOKUP(timeOf, CMSampleBufferGetPresentationTimeStamp);
  LOOKUP(copyAttachment, CVBufferCopyAttachment);
  LOOKUP(getAttachment, CMGetAttachment);
  LOOKUP(releaseCF, CFRelease);
#undef LOOKUP
  if (!formatOf || !imageOf || !mediaOf || !subtypeOf || !dimensionsOf || !timeOf ||
      !copyAttachment || !releaseCF) return;
  metadataKey = objc_retain(string("MetadataDictionary"));
  portKey = objc_retain(string("PortType"));
  frontPort = objc_retain(string("PortTypeFront"));
  if (!metadataKey || !portKey || !frontPort) return;
  renderNative = (Render)(void *)method_getImplementation(renderMethod);
  emitNative = (Emit)(void *)method_getImplementation(emitMethod);
  class_replaceMethod(output, send, (Action)(void *)emitted, method_getTypeEncoding(emitMethod));
  class_replaceMethod(stitcher, draw, (Action)(void *)render, method_getTypeEncoding(renderMethod));
}

__attribute__((constructor)) static void install(void) {
  Obj pool = objc_autoreleasePoolPush();
  installPreview();
  objc_autoreleasePoolPop(pool);
}
