// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

// Small Objective-C runtime surface shared by the two SDK-free Duo adapters.
// The selectors and method encodings below were checked on the V68 guest.
// Missing classes or an unfamiliar ABI leave the original pipeline intact.
typedef void *Obj;
typedef unsigned long Count;
typedef void (*Action)(Obj, Obj);
extern Obj objc_lookUpClass(const char *);
extern Obj sel_registerName(const char *);
extern Obj object_getClass(Obj);
extern Obj class_getInstanceMethod(Obj, Obj);
extern Action method_getImplementation(Obj);
extern const char *method_getTypeEncoding(Obj);
extern Action class_replaceMethod(Obj, Obj, Action, const char *);
extern Obj objc_msgSend(Obj, Obj, ...);
extern Obj objc_autoreleasePoolPush(void);
extern void objc_autoreleasePoolPop(Obj);
extern int strcmp(const char *, const char *);
#define SEL(s) sel_registerName(s)
#define SEND(t, ...) ((t (*)(Obj, Obj, ##__VA_ARGS__))(void *)objc_msgSend)

static inline int has(Obj o, const char *name) {
  return o && class_getInstanceMethod(object_getClass(o), SEL(name)) != 0;
}
static inline Obj prop(Obj o, const char *name) {
  return has(o, name) ? SEND(Obj)(o, SEL(name)) : 0;
}
static inline int flag(Obj o, const char *name) {
  return has(o, name) ? (int)SEND(signed char)(o, SEL(name)) : -1;
}
static inline long number(Obj o, const char *name) {
  return has(o, name) ? SEND(long)(o, SEL(name)) : -1;
}
static inline Obj at(Obj a, long i) {
  return has(a, "objectAtIndex:") ? SEND(Obj, Count)(a, SEL("objectAtIndex:"), (Count)i) : 0;
}
static inline Obj string(const char *s) {
  return SEND(Obj, const char *)(objc_lookUpClass("NSString"), SEL("stringWithUTF8String:"), s);
}
static inline Obj value(Obj dict, Obj key) {
  return key && has(dict, "objectForKey:") ? SEND(Obj, Obj)(dict, SEL("objectForKey:"), key) : 0;
}
static inline int equal(Obj a, Obj b) {
  return a && b && has(a, "isEqual:") && SEND(signed char, Obj)(a, SEL("isEqual:"), b);
}
static inline Obj method(Obj cls, Obj cmd, const char *encoding) {
  Obj m = cls ? class_getInstanceMethod(cls, cmd) : 0;
  const char *t = m ? method_getTypeEncoding(m) : 0;
  return t && !strcmp(t, encoding) && method_getImplementation(m) ? m : 0;
}

// This is the generated profile consumed by provider.m. Restrict both
// adapters to the verified two-lens profile, in either enumeration order.
// The optional microphone does not select a video stream.
static inline int duoProfile(void) {
  Obj cls = objc_lookUpClass("NSDictionary");
  if (!has(cls, "dictionaryWithContentsOfFile:")) return 0;
  Obj path = string("/System/Library/PrivateFrameworks/CMCapture.framework/D27/AVCaptureSession.plist");
  Obj profile = SEND(Obj, Obj)(cls, SEL("dictionaryWithContentsOfFile:"), path);
  Obj devices = value(profile, string("AVCaptureDevices"));
  long n = number(devices, "count");
  if (n != 2 && n != 3) return 0;
  int seen = 0;
  for (long i = 0; i < n; ++i) {
    Obj dev = at(devices, i);
    Obj name = value(dev, string("uniqueName"));
    if (equal(name, string("Microphone"))) continue;
    long id = number(value(dev, string("iDroidStream")), "integerValue");
    Obj port = value(dev, string("iDroidPortType"));
    int bit = 0;
    if (id == 5 && equal(name, string("Back Camera")) && equal(port, string("PortTypeBack"))) bit = 1;
    if (id == 7 && equal(name, string("Front Camera")) && equal(port, string("PortTypeFront"))) bit = 2;
    if (!bit || (seen & bit)) return 0;
    Obj multi = value(dev, string("MultiStream"));
    Obj formats = prop(value(multi, string("FigCaptureStreamFormats")), "allValues");
    if (number(formats, "count") != 1) return 0;
    Obj format = at(formats, 0);
    if (number(value(format, string("SensorWidth")), "integerValue") != 1920 ||
        number(value(format, string("SensorHeight")), "integerValue") != 1440) return 0;
    seen |= bit;
  }
  return seen == 3;
}
