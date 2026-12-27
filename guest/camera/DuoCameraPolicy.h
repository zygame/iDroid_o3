// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

// Only known Camera.app main preview sizes, in points. The clock, window,
// sensor and capture outputs keep their own coordinate systems.
static inline int duoRearAngle(double width, double height) {
  if (!(width > 0 && width < 1200 && height > 0 && height < 1200)) return 0;
  int w = (int)(width + 0.5), h = (int)(height + 0.5);
  if (h >= 663 && h <= 674 && ((w >= 470 && w <= 480) || (w >= 944 && w <= 957))) return 180;
  if (w == 466 && h == 678) return 90;
  return 0;
}

// Both Duo panels show the front preview a quarter turn counterclockwise.
// Zero is a valid target (270 -> 0). A layout caused by our own write must
// not apply another turn. Ignore transient, non-cardinal angles.
static inline int duoFrontAngle(double current, long applied) {
  if (current == applied) return -1;
  if (current == 270) return 0;
  if (current == 0 || current == 90 || current == 180) return (int)current + 90;
  return -1;
}

// Size of the single-camera sample delivered to the front preview sink.
// The native stitcher's negotiated output can be larger than this sample.
static const int duoFrontWidth = 1864, duoFrontHeight = 1398;
typedef struct { double a, b, c, d, tx, ty; } DuoAffine;

static inline double duoMagnitude(double x) { return x < 0 ? -x : x; }

static inline int duoSameTransform(DuoAffine x, DuoAffine y) {
  return duoMagnitude(x.a - y.a) < 1e-6 && duoMagnitude(x.b - y.b) < 1e-6 &&
         duoMagnitude(x.c - y.c) < 1e-6 && duoMagnitude(x.d - y.d) < 1e-6 &&
         duoMagnitude(x.tx - y.tx) < 1e-6 && duoMagnitude(x.ty - y.ty) < 1e-6;
}

// Keep the signed axes that Camera chose, including mirroring. Only increase
// a centered, uniform, cardinal transform. The preview layer clips the excess.
static inline int duoFrontFill(double width, double height, DuoAffine native, DuoAffine *out) {
  if (!duoRearAngle(width, height) || !(duoMagnitude(native.tx) < 0.5 && duoMagnitude(native.ty) < 0.5))
    return 0;
  double a = duoMagnitude(native.a), b = duoMagnitude(native.b);
  double c = duoMagnitude(native.c), d = duoMagnitude(native.d);
  int turned = a < 1e-6 && d < 1e-6 && duoMagnitude(b - c) < 1e-6;
  if (!turned && !(b < 1e-6 && c < 1e-6 && duoMagnitude(a - d) < 1e-6)) return 0;
  double scale = turned ? b : a;
  if (!(scale > 0 && scale < 1)) return 0;
  double sx = width / (turned ? duoFrontHeight : duoFrontWidth);
  double sy = height / (turned ? duoFrontWidth : duoFrontHeight);
  double factor = (sx > sy ? sx : sy) / scale;
  if (!(factor > 1.0001 && factor <= 4)) return 0;
  *out = (DuoAffine){native.a * factor, native.b * factor, native.c * factor, native.d * factor,
                     native.tx, native.ty};
  return 1;
}

// CATransform3D on arm64. The parent scales about the center. Leave the
// queue's own transform alone: AVCapture restores it after a layout pass.
typedef struct { double m[16]; } DuoLayerMatrix;

static inline DuoLayerMatrix duoZoom(double scale) {
  return (DuoLayerMatrix){{scale,0,0,0, 0,scale,0,0, 0,0,1,0, 0,0,0,1}};
}

static inline int duoIsZoom(DuoLayerMatrix t, double scale) {
  DuoLayerMatrix expected = duoZoom(scale);
  for (int i = 0; i < 16; ++i)
    if (!(duoMagnitude(t.m[i] - expected.m[i]) < 1e-6)) return 0;
  return 1;
}

static inline double duoPreviewZoom(double width, double height, DuoAffine slot) {
  DuoAffine filled;
  if (!duoFrontFill(width, height, slot, &filled)) return 1;
  return duoMagnitude(slot.a) > duoMagnitude(slot.b) ? filled.a / slot.a : filled.b / slot.b;
}

// PortType comes from provider.m on the pixel buffer, sometimes also
// propagated into the sample. Never infer the lens from geometry alone.
static inline int duoFrontPorts(int pixelKnown, int pixelFront, int sampleKnown, int sampleFront) {
  return (pixelKnown || sampleKnown) && (!pixelKnown || pixelFront) && (!sampleKnown || sampleFront);
}
